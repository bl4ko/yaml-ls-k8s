package detector

type SchemaResult struct {
	URL   string
	IsCRD bool
}

type Detector interface {
	Detect(content string) []SchemaResult
}

type Chain struct {
	detectors []Detector
}

func NewChain(detectors ...Detector) *Chain {
	return &Chain{detectors: detectors}
}

func (c *Chain) Detect(content string) []SchemaResult {
	var results []SchemaResult
	seen := make(map[string]bool)
	for _, d := range c.detectors {
		for _, r := range d.Detect(content) {
			if !seen[r.URL] {
				seen[r.URL] = true
				results = append(results, r)
			}
		}
	}
	return results
}
