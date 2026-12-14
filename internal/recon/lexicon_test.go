package recon

import (
	"reflect"
	"testing"

	"app/internal/discovery"
)

func lexiconPool(records ...discovery.Record) Pool {
	return NewPool(Scope{Topic: "lexicon", LineageID: "lin_lexicon"}, records)
}

func lexiconDoc(doi, title, abstract string) discovery.Record {
	return testRecord(doi, title, abstract)
}

func TestDefaultLexiconDetectsCVFixtures(t *testing.T) {
	payload := mustDistill(t, lexiconPool(
		lexiconDoc("10.1000/bench-a", "Crop Disease Detection at Scale", "We evaluate the detection model with mAP@0.5 and report inference FPS over the PlantVillage collection."),
		lexiconDoc("10.1000/code-a", "Code Repair Sampling", "We report pass_at_1 and pass_at_k on HumanEval."),
		lexiconDoc("10.1000/uav", "UAV Crop Monitoring with Drones", "We survey field stress with drones and a visible-light camera."),
		lexiconDoc("10.1000/llm", "Large Language Models for Code Repair", "We fine-tune an LLM on HumanEval to repair broken tests."),
	), DistillOptions{})
	if want := map[string]int{"FPS": 1, "mAP": 1, "pass@": 1}; !reflect.DeepEqual(payload.Metrics, want) {
		t.Fatalf("metrics = %v, want %v", payload.Metrics, want)
	}
	if want := map[string]int{"PlantVillage": 1, "HumanEval": 2}; !reflect.DeepEqual(payload.Datasets, want) {
		t.Fatalf("datasets = %v, want %v", payload.Datasets, want)
	}
	byLabel := map[string]School{}
	for _, school := range payload.Schools {
		byLabel[school.Label] = school
	}
	if len(byLabel) != 2 || byLabel["UAV/drone"].N != 1 || byLabel["language model/LLM"].N != 1 {
		t.Fatalf("schools = %+v", payload.Schools)
	}
}

func TestDefaultLexiconPassVariantsMatch(t *testing.T) {
	payload := mustDistill(t, lexiconPool(
		lexiconDoc("10.1000/code-b", "Decoder Sampling", "Greedy decoding is compared against pass@1 estimates."),
		lexiconDoc("10.1000/code-c", "Verifier Sampling", "We measure pass_at_k for the repaired programs."),
	), DistillOptions{})
	if payload.Metrics["pass@"] != 2 {
		t.Fatalf("pass@ = %d, want 2", payload.Metrics["pass@"])
	}
}

func TestDefaultLexiconCoversEveryShippedPattern(t *testing.T) {
	metricsDocs := []struct{ doi, title, abstract string }{
		{"10.2000/m-01", "mAP report", "we report map@0.5 performance"},
		{"10.2000/m-02", "F1 study", "the f1 measure"},
		{"10.2000/m-03", "FPS study", "at 50 fps"},
		{"10.2000/m-04", "IoU study", "iou of boxes"},
		{"10.2000/m-05", "precision study", "high precision"},
		{"10.2000/m-06", "recall study", "higher recall"},
		{"10.2000/m-07", "BLEU study", "bleu score"},
		{"10.2000/m-08", "pass study", "we report pass@1 and pass_at_k"},
		{"10.2000/m-09", "accuracy study", "accuracy improves"},
		{"10.2000/m-10", "exact match study", "exact match rates"},
		{"10.2000/m-11", "codebleu study", "codebleu metric"},
		{"10.2000/m-12", "RMSE report", "we report rmse"},
		{"10.2000/m-13", "MAE study", "lower mae"},
		{"10.2000/m-14", "AUC study", "auc rises"},
		{"10.2000/m-15", "R2 study", "r2 improves"},
		{"10.2000/m-16", "MCC study", "the mcc value"},
		{"10.2000/m-17", "p-value study", "a small p-value"},
		{"10.2000/m-18", "CI study", "the 95% confidence interval"},
		{"10.2000/m-19", "Odds study", "the odds ratio"},
	}
	datasetsDocs := []struct{ doi, title, abstract string }{
		{"10.2000/d-01", "PlantVillage study", "plant village dataset"},
		{"10.2000/d-02", "RoCoLe study", "rocole benchmark"},
		{"10.2000/d-03", "MBPP study", "mbpp tasks"},
		{"10.2000/d-04", "HumanEval study", "humaneval set"},
		{"10.2000/d-05", "SWE-bench study", "swe-bench suite"},
		{"10.2000/d-06", "CodeTransOcean study", "codetransocean corpus"},
		{"10.2000/d-07", "ImageNet study", "imagenet pretraining"},
		{"10.2000/d-08", "COCO study", "coco annotations"},
		{"10.2000/d-09", "MNIST study", "mnist digits"},
		{"10.2000/d-10", "CIFAR study", "cifar10 images"},
		{"10.2000/d-11", "GSM8K study", "gsm8k reasoning"},
		{"10.2000/d-12", "MMLU study", "mmmlu multiple choice"},
		{"10.2000/d-13", "SQuAD study", "squad reading comprehension"},
		{"10.2000/d-14", "MedMNIST study", "medmnist classification"},
		{"10.2000/d-15", "Cityscapes study", "cityscapes segmentation"},
		{"10.2000/d-16", "Pascal VOC study", "pascal voc dataset"},
		{"10.2000/d-17", "ERA5 study", "era5 reanalysis fields"},
		{"10.2000/d-18", "CMIP study", "cmip6 simulations"},
		{"10.2000/d-19", "TCGA study", "tcga expression data"},
		{"10.2000/d-20", "MIMIC study", "the mimic-iv cohort"},
	}
	schoolsDocs := []struct{ doi, title, abstract string }{
		{"10.2000/s-01", "deep learning study", "deep learning models"},
		{"10.2000/s-02", "UAV study", "uav survey with drones"},
		{"10.2000/s-03", "LLM study", "large language models and llms"},
		{"10.2000/s-04", "edge inference study", "edge inference runtime"},
		{"10.2000/s-05", "multispectral study", "multispectral imaging and hyperspectral data"},
		{"10.2000/s-06", "segmentation study", "semantic segmentation task"},
		{"10.2000/s-07", "transformer study", "vision transformers"},
		{"10.2000/s-08", "climate change study", "climate change impacts"},
		{"10.2000/s-09", "global warming study", "global warming trend"},
		{"10.2000/s-10", "precipitation study", "extreme precipitation"},
		{"10.2000/s-11", "drought study", "severe drought"},
		{"10.2000/s-12", "hydrology study", "hydrological modeling"},
		{"10.2000/s-13", "oncology study", "oncology imaging"},
		{"10.2000/s-14", "immunotherapy study", "immunotherapy response"},
		{"10.2000/s-15", "clinical trial study", "randomized controlled trial"},
		{"10.2000/s-16", "MRI study", "magnetic resonance imaging"},
		{"10.2000/s-17", "credit risk study", "credit risk models"},
		{"10.2000/s-18", "causal inference study", "causal inference methods"},
		{"10.2000/s-19", "econometrics study", "econometric analysis"},
		{"10.2000/s-20", "learning analytics study", "learning analytics dashboards"},
		{"10.2000/s-21", "self-regulated learning study", "self-regulated learning"},
		{"10.2000/s-22", "qualitative study", "qualitative content analysis"},
		{"10.2000/s-23", "DFT study", "density functional theory"},
		{"10.2000/s-24", "molecular dynamics study", "molecular dynamics simulations"},
		{"10.2000/s-25", "interatomic potentials study", "machine-learned interatomic potentials"},
	}
	records := make([]discovery.Record, 0, len(metricsDocs)+len(datasetsDocs)+len(schoolsDocs))
	for _, docs := range [][]struct{ doi, title, abstract string }{metricsDocs, datasetsDocs, schoolsDocs} {
		for _, doc := range docs {
			records = append(records, lexiconDoc(doc.doi, doc.title, doc.abstract))
		}
	}
	payload := mustDistill(t, lexiconPool(records...), DistillOptions{})

	wantMetrics := map[string]bool{
		"mAP": true, "F1": true, "FPS": true, "IoU": true, "precision": true,
		"recall": true, "BLEU": true, "pass@": true, "accuracy": true,
		"exact match": true, "codebleu": true, "RMSE": true, "MAE": true,
		"AUC": true, "R2": true, "MCC": true, "p-value": true,
		"confidence interval": true, "odds ratio": true,
	}
	for label := range wantMetrics {
		if payload.Metrics[label] == 0 {
			t.Errorf("metric %q not detected", label)
		}
	}
	if len(payload.Metrics) != len(wantMetrics) {
		t.Errorf("metrics = %v", payload.Metrics)
	}
	wantDatasets := map[string]bool{
		"PlantVillage": true, "RoCoLe": true, "MBPP": true, "HumanEval": true,
		"SWE-bench": true, "CodeTransOcean": true, "ImageNet": true, "COCO": true,
		"MNIST": true, "CIFAR": true, "GSM8K": true, "MMLU": true, "SQuAD": true,
		"MedMNIST": true, "Cityscapes": true, "Pascal VOC": true, "ERA5": true,
		"CMIP": true, "TCGA": true, "MIMIC": true,
	}
	for label := range wantDatasets {
		if payload.Datasets[label] == 0 {
			t.Errorf("dataset %q not detected", label)
		}
	}
	if len(payload.Datasets) != len(wantDatasets) {
		t.Errorf("datasets = %v", payload.Datasets)
	}
	wantSchools := map[string]bool{
		"deep learning": true, "UAV/drone": true, "language model/LLM": true,
		"edge inference": true, "multispectral/hyperspectral": true,
		"segmentation": true, "transformer": true, "climate science": true,
		"global warming": true, "precipitation": true, "drought": true,
		"hydrology": true, "oncology": true, "immunotherapy": true,
		"clinical trial": true, "MRI": true, "credit risk": true,
		"causal inference": true, "econometrics": true,
		"learning analytics": true, "self-regulated learning": true,
		"qualitative research": true, "DFT": true, "molecular dynamics": true,
		"interatomic potentials": true,
	}
	for _, school := range payload.Schools {
		if !wantSchools[school.Label] {
			t.Errorf("unexpected school %q", school.Label)
		}
		delete(wantSchools, school.Label)
	}
	for label := range wantSchools {
		t.Errorf("school %q not detected", label)
	}
}

func TestExplicitDefaultLexiconIsIdenticalToOmitted(t *testing.T) {
	pool := lexiconPool(
		lexiconDoc("10.1000/det-a", "Deep Learning Disease Detection", "We detect crop disease with deep learning and report mAP@0.5 on PlantVillage."),
		lexiconDoc("10.1000/det-b", "UAV-Based Crop Monitoring", "Drones capture field images for disease detection."),
	)
	omitted := mustDistill(t, pool, DistillOptions{})
	lexicon := DefaultLexicon()
	explicit := mustDistill(t, pool, DistillOptions{Lexicon: &lexicon})
	if !reflect.DeepEqual(omitted, explicit) {
		t.Fatal("explicit default lexicon changed the payload")
	}
}

func TestDefaultLexiconReturnsCopies(t *testing.T) {
	first := DefaultLexicon()
	first.Metrics[0].Label = "MUTATED"
	first.Schools = first.Schools[:1]
	second := DefaultLexicon()
	if second.Metrics[0].Label == "MUTATED" || len(second.Schools) != len(defaultSchools) {
		t.Fatal("DefaultLexicon exposed its package tables")
	}
}

func oncologyLexicon() Lexicon {
	return Lexicon{
		Version: "oncology-test-v1",
		Metrics: []Pattern{
			{Regex: `\bos\b`, Label: "OS"},
			{Regex: `\bdfs\b`, Label: "DFS"},
			{Regex: `\borr\b`, Label: "ORR"},
			{Regex: `\bpfs\b`, Label: "PFS"},
		},
		Datasets: []Pattern{
			{Regex: `\btcga\b`, Label: "TCGA"},
			{Regex: `\bgdc\b`, Label: "GDC"},
		},
		Schools: []Pattern{
			{Regex: `\bimmunotherapy\b`, Label: "immunotherapy"},
			{Regex: `\bcheckpoint[ -]?inhibitors?\b`, Label: "checkpoint inhibitor"},
		},
	}
}

func oncologyPool() Pool {
	return lexiconPool(
		lexiconDoc(
			"10.3000/onc-1",
			"Oncology Outcomes",
			"We analyze overall survival (OS) and disease-free survival (DFS) in immunotherapy patients receiving checkpoint inhibitors, using TCGA expression data.",
		),
		lexiconDoc(
			"10.3000/onc-2",
			"Response Prediction",
			"Objective response rate (ORR) and progression-free survival (PFS) predict survival in immunotherapy cohorts.",
		),
		lexiconDoc(
			"10.3000/onc-3",
			"Benchmark Comparison",
			"We compare detection mAP@0.5 on COCO with our oncology imaging model.",
		),
	)
}

func TestOncologyLexiconDetectsOwnTermsAndNotCV(t *testing.T) {
	lexicon := oncologyLexicon()
	payload := mustDistill(t, oncologyPool(), DistillOptions{Lexicon: &lexicon})
	if want := map[string]int{"DFS": 1, "ORR": 1, "OS": 1, "PFS": 1}; !reflect.DeepEqual(payload.Metrics, want) {
		t.Fatalf("metrics = %v, want %v", payload.Metrics, want)
	}
	if want := map[string]int{"TCGA": 1}; !reflect.DeepEqual(payload.Datasets, want) {
		t.Fatalf("datasets = %v, want %v", payload.Datasets, want)
	}
	byLabel := map[string]School{}
	for _, school := range payload.Schools {
		byLabel[school.Label] = school
	}
	if len(byLabel) != 2 || byLabel["immunotherapy"].N != 2 {
		t.Fatalf("schools = %+v", payload.Schools)
	}
	if _, ok := payload.Metrics["mAP"]; ok {
		t.Fatal("CV-era metric leaked through the custom lexicon")
	}
	if _, ok := payload.Datasets["COCO"]; ok {
		t.Fatal("CV-era dataset leaked through the custom lexicon")
	}
}

func TestDefaultLexiconOnOncologyPoolCatchesBroadButNotSpecialized(t *testing.T) {
	payload := mustDistill(t, oncologyPool(), DistillOptions{})
	if want := map[string]int{"mAP": 1}; !reflect.DeepEqual(payload.Metrics, want) {
		t.Fatalf("metrics = %v, want %v", payload.Metrics, want)
	}
	if want := map[string]int{"COCO": 1, "TCGA": 1}; !reflect.DeepEqual(payload.Datasets, want) {
		t.Fatalf("datasets = %v, want %v", payload.Datasets, want)
	}
	byLabel := map[string]School{}
	for _, school := range payload.Schools {
		byLabel[school.Label] = school
	}
	if len(byLabel) != 2 || byLabel["immunotherapy"].N != 2 {
		t.Fatalf("schools = %+v", payload.Schools)
	}
	if _, ok := payload.Metrics["OS"]; ok {
		t.Fatal("specialized metric should require a niche lexicon")
	}
	if _, ok := byLabel["checkpoint inhibitor"]; ok {
		t.Fatal("specialized school should require a niche lexicon")
	}
}

func TestDefaultLexiconSurfacesCrossDomainSignal(t *testing.T) {
	payload := mustDistill(t, lexiconPool(
		lexiconDoc(
			"10.4000/cli-1",
			"Attributing heat extremes",
			"Climate change intensifies drought and extreme precipitation; detection and attribution relies on climate models and reanalysis like ERA5.",
		),
		lexiconDoc(
			"10.4000/fin-1",
			"Credit scoring with tree ensembles",
			"We train models for credit risk on default outcomes and benchmark each model's AUC and MCC.",
		),
		lexiconDoc(
			"10.4000/edu-1",
			"Self-regulated learning dashboards",
			"Learning analytics dashboards support self-regulated learning; we report accuracy and RMSE on log traces.",
		),
	), DistillOptions{})
	schools := map[string]School{}
	for _, school := range payload.Schools {
		schools[school.Label] = school
	}
	for _, expected := range []string{"climate science", "drought", "precipitation", "credit risk"} {
		if schools[expected].N != 1 {
			t.Errorf("school %q = %+v", expected, schools[expected])
		}
	}
	for _, expected := range []string{"learning analytics", "self-regulated learning"} {
		if _, ok := schools[expected]; !ok {
			t.Errorf("school %q missing", expected)
		}
	}
	if payload.Datasets["ERA5"] != 1 {
		t.Errorf("datasets = %v", payload.Datasets)
	}
	for _, expected := range []string{"AUC", "MCC"} {
		if payload.Metrics[expected] != 1 {
			t.Errorf("metric %q = %d", expected, payload.Metrics[expected])
		}
	}
}

func TestMergeLexiconsPrecedenceAndBaseUntouched(t *testing.T) {
	base := Lexicon{
		Version:  "base-v1",
		Metrics:  []Pattern{{Regex: `\bmap\b`, Label: "mAP"}, {Regex: `\bf1\b`, Label: "F1"}},
		Datasets: []Pattern{{Regex: `\bcoco\b`, Label: "COCO"}},
		Schools:  []Pattern{{Regex: `\bdeep learning\b`, Label: "deep learning"}},
	}
	extra := Lexicon{
		Metrics: []Pattern{{Regex: `\bmap\b`, Label: "MAP-OVERRIDE"}, {Regex: `\bos\b`, Label: "OS"}},
	}
	merged := MergeLexicons(base, extra)
	if merged.Metrics[0].Label != "MAP-OVERRIDE" {
		t.Fatalf("overlapping pattern = %+v", merged.Metrics[0])
	}
	if merged.Metrics[1].Label != "F1" {
		t.Fatalf("base-only pattern = %+v", merged.Metrics[1])
	}
	if merged.Datasets[0].Label != "COCO" || merged.Schools[0].Label != "deep learning" {
		t.Fatalf("untouched fields changed: %+v", merged)
	}
	if merged.Metrics[2].Label != "OS" {
		t.Fatalf("extra-only pattern = %+v", merged.Metrics[2])
	}
	if merged.Version != "base-v1" {
		t.Fatalf("version = %q, want base's", merged.Version)
	}
	if base.Metrics[0].Label != "mAP" || extra.Metrics[0].Label != "MAP-OVERRIDE" {
		t.Fatal("merge mutated an input")
	}
}

func TestMergeLexiconsIndependentResult(t *testing.T) {
	base := Lexicon{Metrics: []Pattern{{Regex: `\ba\b`, Label: "A"}}}
	extra := Lexicon{Metrics: []Pattern{{Regex: `\ba\b`, Label: "A2"}, {Regex: `\bb\b`, Label: "B"}}}
	merged := MergeLexicons(base, extra)
	merged.Metrics[1].Label = "CHANGED"
	if extra.Metrics[1].Label != "B" || base.Metrics[0].Label != "A" {
		t.Fatal("merged result shares state with an input")
	}
}

func TestMergeLexiconsWithEmptyExtraPreservesBase(t *testing.T) {
	base := Lexicon{
		Version:  "base-v1",
		Metrics:  []Pattern{{Regex: `\bx\b`, Label: "X"}},
		Datasets: []Pattern{{Regex: `\by\b`, Label: "Y"}},
		Schools:  []Pattern{{Regex: `\bz\b`, Label: "Z"}},
	}
	merged := MergeLexicons(base, Lexicon{})
	if !reflect.DeepEqual(merged.Metrics, base.Metrics) ||
		!reflect.DeepEqual(merged.Datasets, base.Datasets) ||
		!reflect.DeepEqual(merged.Schools, base.Schools) {
		t.Fatalf("merged = %+v, want %+v", merged, base)
	}
}

func TestMergeLexiconsOntoDefaultKeepsCVMetricsWhenAddingOncology(t *testing.T) {
	merged := MergeLexicons(DefaultLexicon(), Lexicon{
		Version:  "oncology-test-v1",
		Metrics:  []Pattern{{Regex: `\bos\b`, Label: "OS"}},
		Datasets: []Pattern{{Regex: `\btcga\b`, Label: "TCGA"}},
	})
	payload := mustDistill(t, oncologyPool(), DistillOptions{Lexicon: &merged})
	if payload.Metrics["mAP"] != 1 || payload.Datasets["COCO"] != 1 {
		t.Fatalf("CV defaults lost: metrics=%v datasets=%v", payload.Metrics, payload.Datasets)
	}
	if payload.Metrics["OS"] != 1 || payload.Datasets["TCGA"] != 1 {
		t.Fatalf("overlay patterns missing: metrics=%v datasets=%v", payload.Metrics, payload.Datasets)
	}
	if payload.LexiconVersion != "oncology-test-v1" {
		t.Fatalf("lexicon version = %q", payload.LexiconVersion)
	}
}

func TestInvalidLexiconPatternIsRejected(t *testing.T) {
	cases := []struct {
		name    string
		lexicon Lexicon
	}{
		{"metrics", Lexicon{Metrics: []Pattern{{Regex: `(unclosed`, Label: "bad"}}}},
		{"datasets", Lexicon{Datasets: []Pattern{{Regex: `[`, Label: "bad"}}}},
		{"schools", Lexicon{Schools: []Pattern{{Regex: `a{2,1}`, Label: "bad"}}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Distill(lexiconPool(), DistillOptions{Lexicon: &test.lexicon}); err == nil {
				t.Fatal("expected an invalid pattern error")
			}
		})
	}
}
