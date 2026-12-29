// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package yaml_test

import (
	"fmt"
	"strings"

	"bloomfx.dev/bloom"
	"bloomfx.dev/petals/content/data"
	"bloomfx.dev/petals/content/data/yaml"
	"github.com/charmbracelet/x/ansi"
)

// The nodes go to the explorer, which can also write them as YAML.
func ExampleParse() {
	docs, err := yaml.Parse([]byte(`
image: &image ghcr.io/acme/api:1.4.2
replicas: 3
sidecar:
  image: *image
  args: []
`))
	if err != nil {
		fmt.Println(err)
		return
	}
	m := data.New(docs...).Syntax(data.YAML).ExpandTo(2)
	for line := range strings.Lines(ansi.Strip(bloom.Render(48, 6, m))) {
		fmt.Println(strings.TrimRight(line, " \n"))
	}
	// Output:
	// ▎   image: &image ghcr.io/acme/api:1.4.2
	//     replicas: 3
	//   ▾ sidecar:  2 keys
	//   │   image: *image ghcr.io/acme/api:1.4.2
	//   │   args: []
	//   path .image                 y path · Y value
}
