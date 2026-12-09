package nexus

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
)

//go:embed example.ris
var exampleRIS []byte

//go:embed protocol.json
var exampleProtocol []byte

//go:embed protocol.canonical.json
var canonicalProtocol []byte

const protocolFingerprint = "sha256:4690ffbab06f8f67d6c4d131365452cc7d763fdf2bc74889f30931933b81d4f6"
const inputLimit = 32768

type Study struct {
	ID        string
	Position  int
	StartLine int
	EndLine   int
	Title     string
	Year      string
	Authors   []string
}
type Artifact struct {
	Profile     string
	RunID       string
	SourceSHA   string
	ProtocolSHA string
	Studies     []Study
}
type Run struct {
	ID                   string
	WorkspaceID          string `db:"workspace_id"`
	SourceSHA            string `db:"source_sha"`
	ProtocolRawSHA       string `db:"protocol_raw_sha"`
	ProtocolCanonicalSHA string `db:"protocol_canonical_sha"`
	ArtifactSHA          string `db:"artifact_sha"`
	Source               []byte
	Protocol             []byte
	Artifact             []byte
	ImportedAt           string `db:"imported_at"`
}

type invalid string

func (e invalid) Error() string { return string(e) }
func digest(b []byte) string    { return fmt.Sprintf("sha256:%x", sha256.Sum256(b)) }

func validateProtocol(raw []byte) error {
	var received, expected any
	if len(raw) > inputLimit || jsonv2.Unmarshal(raw, &received) != nil {
		return invalid("Protocol JSON is malformed or exceeds 32 KiB.")
	}
	if jsonv2.Unmarshal(canonicalProtocol, &expected) != nil || digest(canonicalProtocol) != protocolFingerprint {
		return errors.New("embedded native protocol vector failed verification")
	}
	if !reflect.DeepEqual(received, expected) {
		return invalid("This lab accepts the supplied Nexus protocol fixture. Download it and retry.")
	}
	return nil
}

func readRIS(raw []byte, sourceSHA string) ([]Study, error) {
	if len(raw) > inputLimit || !utf8.Valid(raw) {
		return nil, invalid("Choose a UTF-8 RIS file up to 32 KiB.")
	}
	var studies []Study
	var current *Study
	lines := strings.Split(strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n"), "\n")
	for index, line := range lines {
		number := index + 1
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) < 5 || line[2:5] != "  -" {
			return nil, invalid(fmt.Sprintf("Invalid RIS tag at line %d.", number))
		}
		tag, value := line[:2], strings.TrimSpace(line[5:])
		if tag == "TY" && current == nil && value == "JOUR" {
			if len(studies) >= 100 {
				return nil, invalid("Import at most 100 journal records.")
			}
			current = &Study{Position: len(studies) + 1, StartLine: number}
			continue
		}
		if current == nil {
			return nil, invalid(fmt.Sprintf("Expected TY  - JOUR at line %d.", number))
		}
		switch tag {
		case "TI", "T1":
			if value == "" || current.Title != "" {
				return nil, invalid(fmt.Sprintf("Missing or repeated title at line %d.", number))
			}
			current.Title = value
		case "AU":
			if value == "" {
				return nil, invalid(fmt.Sprintf("Empty author at line %d.", number))
			}
			current.Authors = append(current.Authors, value)
		case "PY":
			year, err := strconv.Atoi(value)
			if err != nil || year < 1000 || year > 9999 || len(value) != 4 || current.Year != "" {
				return nil, invalid(fmt.Sprintf("Expected one four-digit year at line %d.", number))
			}
			current.Year = value
		case "ER":
			if value != "" || current.Title == "" {
				return nil, invalid(fmt.Sprintf("Record needs a title and an empty ER tag at line %d.", number))
			}
			current.ID = fmt.Sprintf("STUDY-%s-%d", sourceSHA[7:], current.Position)
			current.EndLine = number
			studies = append(studies, *current)
			current = nil
		default:
			return nil, invalid(fmt.Sprintf("Unsupported RIS tag %s at line %d.", tag, number))
		}
	}
	if current != nil || len(studies) == 0 {
		return nil, invalid("Supply at least one complete journal record ending in ER.")
	}
	return studies, nil
}

func derive(workspaceID string, source, protocol []byte) (Run, error) {
	if err := validateProtocol(protocol); err != nil {
		return Run{}, err
	}
	sourceSHA := digest(source)
	studies, err := readRIS(source, sourceSHA)
	if err != nil {
		return Run{}, err
	}
	id := "RUN-" + digest([]byte(workspaceID + ":" + sourceSHA + ":" + protocolFingerprint))[7:]
	artifact, err := json.Marshal(Artifact{"audit-ris-v1", id, sourceSHA, protocolFingerprint, studies})
	if err != nil {
		return Run{}, err
	}
	return Run{ID: id, WorkspaceID: workspaceID, SourceSHA: sourceSHA, ProtocolRawSHA: digest(protocol), ProtocolCanonicalSHA: protocolFingerprint, ArtifactSHA: digest(artifact), Source: source, Protocol: protocol, Artifact: artifact}, nil
}

func save(ctx context.Context, workspaceID string, source, protocol []byte) (id string, err error) {
	run, err := derive(workspaceID, source, protocol)
	if err != nil {
		return "", err
	}
	err = db.Transaction(ctx, func(ctx context.Context) error {
		_, err := db.Exec(ctx, `INSERT INTO audit_runs(id,workspace_id,source_sha,protocol_raw_sha,protocol_canonical_sha,artifact_sha,source,protocol,artifact,imported_at) VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(workspace_id,source_sha) DO NOTHING`,
			run.ID, workspaceID, run.SourceSHA, run.ProtocolRawSHA, run.ProtocolCanonicalSHA, run.ArtifactSHA,
			run.Source, run.Protocol, run.Artifact, time.Now().UTC().Format(time.RFC3339))
		if err != nil {
			return err
		}
		existing, err := loadRun(ctx, workspaceID, run.ID)
		if err != nil {
			return err
		}
		_, checks := verify(existing)
		for _, check := range checks {
			if !check.OK {
				return invalid("The existing run failed verification. No import was written.")
			}
		}
		return nil
	})
	return run.ID, err
}

func loadRun(ctx context.Context, workspaceID, id string) (Run, error) {
	return db.SelectOne[Run](ctx, "SELECT id,workspace_id,source_sha,protocol_raw_sha,protocol_canonical_sha,artifact_sha,source,protocol,artifact,imported_at FROM audit_runs WHERE workspace_id=? AND id=?", workspaceID, id)
}

type Check struct {
	Label string
	OK    bool
}

func verify(run Run) (Artifact, []Check) {
	computed, err := derive(run.WorkspaceID, run.Source, run.Protocol)
	checks := []Check{
		{"Source bytes match SHA-256", digest(run.Source) == run.SourceSHA},
		{"Protocol bytes match SHA-256", digest(run.Protocol) == run.ProtocolRawSHA},
		{"Native protocol fixture and canonical fingerprint match", validateProtocol(run.Protocol) == nil && run.ProtocolCanonicalSHA == protocolFingerprint},
		{"Artifact bytes match SHA-256", digest(run.Artifact) == run.ArtifactSHA},
		{"Rebuilt artifact matches the source records, protocol and run", err == nil && computed.ID == run.ID && bytes.Equal(computed.Artifact, run.Artifact)},
	}
	for _, check := range checks {
		if !check.OK {
			return Artifact{}, checks
		}
	}
	var artifact Artifact
	if err := json.Unmarshal(computed.Artifact, &artifact); err != nil {
		panic(err)
	}
	return artifact, checks
}
