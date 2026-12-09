param([Parameter(Mandatory)][string]$PythonRepo)
$ErrorActionPreference = 'Stop'
$commit = 'a0191cc6b9d2eb39f2739aad7b4b808b745dc45d'
function Family([string]$p) {
  switch -Regex ($p) {
    '^scholar_(protocol)/|(^|/)(inception|workspace|workspaces|protocol|contract|canonical|genesis|identity)' { return '01' }
    '^(scholar_search)/|(^|/)(recon|discovery|harvest|citation_chase|hydration|search)|acquisition|unpaywall' { return '03' }
    '^scholar_(pdf|rag|graph|verify)/|agent_extract|index_acceptance|(^|/)(pdf|rag|graph|verification|extraction|indexing)|claims/' { return '04' }
    '(^|/)(synthesis|matrix)|integrations/|latex_typst|obsidian|zotero|report|export' { return '05' }
    '(^|/)(authority|screening|corpus)|rescreen|audit_log|screening_|screening-' { return '02' }
    default { return '06' }
  }
}
function Module([string]$path) {
  switch -Regex ($path) {
    '^src/scholar_harness/(inception/(grounded|grounding)\.py)' { return '03' }
    '^src/scholar_harness/(contracts|workspace|inception)/' { return '01' }
    '^src/scholar_harness/(screening|authority)/|^src/scholar_harness/(audit_log|agent_screen|corpus_accept|rescreen_workspace)\.py' { return '02' }
    '^src/scholar_harness/(orchestrator|pipeline_executor|handoff|doctor|mcp_setup|cli)\.py|^src/scholar_harness/(console|skills_portability|capabilities)/' { return '06' }
    '^src/scholar_agent/' { return '06' }
    '^apps/' { return '06' }
    '^tests/(authority|inception|recon|cli|console|mcp)/' {
       if ($path -match '^tests/authority/') { return '02' }; if ($path -match '^tests/inception/') { return '01' }
       if ($path -match '^tests/recon/') { return '03' }; return '06'
    }
    '^tests/fixtures/' { return 'QA' }
    '^tests/kits/(?<kit>[^/]+)' {
       $kit=$Matches.kit
       switch -Regex ($kit) {'protocol'{return '01'}; 'search'{return '03'}; 'pdf|rag|graph|verify'{return '04'}; default{return '06'}}
    }
    '^tests/.*(screening|corpus)' { return '02' }
    '^tests/' { $leaf=Split-Path -Leaf $path; return (Family ($leaf -replace '^test_', '')) }
    '^src/' { return (Family ($path.Substring(4))) }
    '^latex/' { return '05' }
    '^specs/' { return (Family $path) }
    '^\.agents/|^scripts/|^roles/|^\.claude/|^\.opencode/|^\.github/|^deploy|^pyproject\.toml$|^hatch_build\.py$|^uv\.lock$|^opencode\.json$' { return '06' }
    default { throw "Classification missing for $path" }
  }
}
$rows = foreach($path in (git -C $PythonRepo ls-tree -r --name-only $commit)) {
  if($path -notmatch '^(src/|tests/|apps/|latex/|specs/|scripts/|roles/|\.agents/|\.claude/|\.opencode/|\.github/|deploy|pyproject\.toml$|hatch_build\.py$|uv\.lock$|opencode\.json$)'){continue}
  $kind = switch -Regex ($path) {
    '^tests/fixtures/' {'fixture';break}
    '^tests/' {if($path -match '(^|/)test_.*\.py$'){'python-test'}else{'test-support'};break}
    '^apps/.*(tests/|tests-browser/)' {'ui-test-or-support';break}
    '^apps/' {'ui-or-build';break}
    '^src/.*\.py$' {'python-source';break}
    '^src/' {'schema-or-runtime-data';break}
    default {'repo-support'}
  }
  [pscustomobject]@{path=$path; kind=$kind; owner=(Module $path)}
}
if($LASTEXITCODE -ne 0 -or !$rows){throw 'No tracked baseline paths read'}
$rows | Export-Csv -LiteralPath (Join-Path $PSScriptRoot 'python-file-inventory.csv') -Encoding utf8
$rows | Group-Object -Property kind | Select-Object Name,Count
