package recon

// Pattern is one lexicon rule: a regular expression and the canonical label
// distillation emits when it matches. Slice order is preserved because school
// grouping iterates the table in order.
type Pattern struct {
	Regex string `json:"regex"`
	Label string `json:"label"`
}

// Lexicon is the per-domain pattern configuration for schools, metrics and
// datasets. The shipped default is versioned; callers may merge their own
// field patterns without mutating it.
type Lexicon struct {
	Version  string    `json:"version"`
	Metrics  []Pattern `json:"metrics"`
	Datasets []Pattern `json:"datasets"`
	Schools  []Pattern `json:"schools"`
}

// DefaultLexiconVersion identifies the shipped tables below. Change it when a
// pattern is added, removed or relabelled: distillation payloads record it.
const DefaultLexiconVersion = "recon-lexicon-v1"

var defaultMetrics = []Pattern{
	{Regex: `\bmap(?:@[\d.:]+|\d[\d.]*)\b`, Label: "mAP"},
	{Regex: `\bf1\b`, Label: "F1"},
	{Regex: `\bfps\b`, Label: "FPS"},
	{Regex: `\biou\b`, Label: "IoU"},
	{Regex: `\bprecision\b`, Label: "precision"},
	{Regex: `\brecall\b`, Label: "recall"},
	{Regex: `\bbleu\b`, Label: "BLEU"},
	{Regex: `\bpass(?:@|_?at)[\s_]*(?:\d+|k)\b`, Label: "pass@"},
	{Regex: `\baccuracy\b`, Label: "accuracy"},
	{Regex: `exact\s+match`, Label: "exact match"},
	{Regex: `\bcodebleu\b`, Label: "codebleu"},
	{Regex: `\brmse\b`, Label: "RMSE"},
	{Regex: `\bmae\b`, Label: "MAE"},
	{Regex: `\bauc\b`, Label: "AUC"},
	{Regex: `\br2\b`, Label: "R2"},
	{Regex: `\bmcc\b`, Label: "MCC"},
	{Regex: `\bp[- ]?value\b`, Label: "p-value"},
	{Regex: `\b(?:95% )?confidence interval\b`, Label: "confidence interval"},
	{Regex: `\bodds ratio\b`, Label: "odds ratio"},
}

var defaultDatasets = []Pattern{
	{Regex: `\bplant[ -]?village\b`, Label: "PlantVillage"},
	{Regex: `\brocole\b`, Label: "RoCoLe"},
	{Regex: `\bmbpp\b`, Label: "MBPP"},
	{Regex: `\bhumaneval\b`, Label: "HumanEval"},
	{Regex: `\bswe[ -]?bench\b`, Label: "SWE-bench"},
	{Regex: `\bcodetransocean\b`, Label: "CodeTransOcean"},
	{Regex: `\bimagenet\b`, Label: "ImageNet"},
	{Regex: `\bcoco\b`, Label: "COCO"},
	{Regex: `\bmnist\b`, Label: "MNIST"},
	{Regex: `\bcifar(?:-?\d+)?\b`, Label: "CIFAR"},
	{Regex: `\bgsm8?k\b`, Label: "GSM8K"},
	{Regex: `\bmmmlu\b`, Label: "MMLU"},
	{Regex: `\bsquad\b`, Label: "SQuAD"},
	{Regex: `\bmedmnist\b`, Label: "MedMNIST"},
	{Regex: `\bcityscapes\b`, Label: "Cityscapes"},
	{Regex: `\bpascal[ -]?voc\b`, Label: "Pascal VOC"},
	{Regex: `\bera5\b`, Label: "ERA5"},
	{Regex: `\bcmip\d?\b`, Label: "CMIP"},
	{Regex: `\btcga\b`, Label: "TCGA"},
	{Regex: `\bmimic(?:-iii|-iv)?\b`, Label: "MIMIC"},
}

var defaultSchools = []Pattern{
	{Regex: `\bdeep[- ]?learning\b`, Label: "deep learning"},
	{Regex: `\b(?:uavs?|unmanned aerial vehicles?|drones?)\b`, Label: "UAV/drone"},
	{Regex: `\b(?:llms?|large[- ]?language[- ]?models?|language[- ]?models?)\b`, Label: "language model/LLM"},
	{Regex: `\bedge[- ]?inference\b`, Label: "edge inference"},
	{Regex: `\b(?:multi|hyper)[- ]?spectral\b`, Label: "multispectral/hyperspectral"},
	{Regex: `\bsegmentations?\b`, Label: "segmentation"},
	{Regex: `\btransformers?\b`, Label: "transformer"},
	{Regex: `\bclimate[- ]?change\b`, Label: "climate science"},
	{Regex: `\bglobal[- ]?warming\b`, Label: "global warming"},
	{Regex: `\b(?:precipitation|rainfall)\b`, Label: "precipitation"},
	{Regex: `\bdroughts?\b`, Label: "drought"},
	{Regex: `\bhydrolog(?:y|ical)\b`, Label: "hydrology"},
	{Regex: `\b(?:oncology|oncologic|cancers?|tumou?rs?)\b`, Label: "oncology"},
	{Regex: `\bimmunotherapy\b`, Label: "immunotherapy"},
	{Regex: `\b(?:clinical|randomi[sz]ed controlled) trials?\b`, Label: "clinical trial"},
	{Regex: `\b(?:magnetic resonance imaging|mri)\b`, Label: "MRI"},
	{Regex: `\bcredit (?:risk|scoring)\b`, Label: "credit risk"},
	{Regex: `\bcausal inference\b`, Label: "causal inference"},
	{Regex: `\beconometrics?\b`, Label: "econometrics"},
	{Regex: `\blearning analytics\b`, Label: "learning analytics"},
	{Regex: `\bself[- ]?regulated learning\b`, Label: "self-regulated learning"},
	{Regex: `\bqualitative (?:research|content analysis|analysis)\b`, Label: "qualitative research"},
	{Regex: `\b(?:density functional|first[- ]principles?|dft)\b`, Label: "DFT"},
	{Regex: `\bmolecular dynamics\b`, Label: "molecular dynamics"},
	{Regex: `\binteratomic potentials?\b`, Label: "interatomic potentials"},
}

// DefaultLexicon returns the shipped cross-domain lexicon. The slices are
// copied on every call so a caller cannot mutate the package tables.
func DefaultLexicon() Lexicon {
	return Lexicon{
		Version:  DefaultLexiconVersion,
		Metrics:  clonePatterns(defaultMetrics),
		Datasets: clonePatterns(defaultDatasets),
		Schools:  clonePatterns(defaultSchools),
	}
}

// MergeLexicons overlays extra onto base field by field. An existing pattern
// takes extra's label in place; extra-only patterns are appended in extra's
// order. Neither input is mutated. The result keeps base's version unless
// extra declares one, since an overlay is not a shipped lexicon on its own.
func MergeLexicons(base, extra Lexicon) Lexicon {
	merged := Lexicon{
		Version:  base.Version,
		Metrics:  mergePatterns(base.Metrics, extra.Metrics),
		Datasets: mergePatterns(base.Datasets, extra.Datasets),
		Schools:  mergePatterns(base.Schools, extra.Schools),
	}
	if extra.Version != "" {
		merged.Version = extra.Version
	}
	return merged
}

func clonePatterns(patterns []Pattern) []Pattern {
	return append([]Pattern(nil), patterns...)
}

func mergePatterns(base, extra []Pattern) []Pattern {
	merged := clonePatterns(base)
	index := make(map[string]int, len(merged))
	for i, pattern := range merged {
		index[pattern.Regex] = i
	}
	for _, pattern := range extra {
		if i, ok := index[pattern.Regex]; ok {
			merged[i].Label = pattern.Label
			continue
		}
		index[pattern.Regex] = len(merged)
		merged = append(merged, pattern)
	}
	return merged
}

func cloneLexicon(lexicon Lexicon) Lexicon {
	return Lexicon{
		Version:  lexicon.Version,
		Metrics:  clonePatterns(lexicon.Metrics),
		Datasets: clonePatterns(lexicon.Datasets),
		Schools:  clonePatterns(lexicon.Schools),
	}
}
