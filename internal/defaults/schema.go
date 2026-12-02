package defaults

import (
	"fmt"

	"helm.sh/helm/v3/pkg/chart"

	"github.com/ckoehn/helm-values-tidy/internal/schema"
)

// Schema returns the structure declared by the values.schema.json files of c
// and its subcharts, laid out like Build lays out the values: subchart
// schemas under the dependency's alias (or name), merged with what the
// parent declares there, and subchart globals added to the top-level
// "global". It returns nil if no chart has a usable schema. A schema that
// can't be parsed is skipped with a warning.
func Schema(c *chart.Chart) (*schema.Node, []string) {
	var (
		n     *schema.Node
		warns []string
	)
	if len(c.Schema) > 0 {
		parsed, err := schema.Parse(c.Schema)
		if err != nil {
			warns = append(warns, fmt.Sprintf("chart %s: values.schema.json: %v; ignoring it", c.Name(), err))
		} else {
			n = parsed
		}
	}
	for _, sub := range c.Dependencies() {
		subNode, subWarns := Schema(sub)
		warns = append(warns, subWarns...)
		if subNode == nil {
			continue
		}
		for _, key := range keysFor(c, sub) {
			n = n.Merge(&schema.Node{Props: map[string]*schema.Node{key: subNode}})
		}
		if g := subNode.Child("global"); g != nil {
			n = n.Merge(&schema.Node{Props: map[string]*schema.Node{"global": g}})
		}
	}
	return n, warns
}
