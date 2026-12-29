package editor

import "testing"

// Converting a selection of several lines to a naming convention converts
// each line, which stays a line with its indentation.
func TestNamingCaseKeepsLines(t *testing.T) {
	for _, tc := range []struct {
		cmd  Command
		want string
	}{
		{SnakeCase, "\tfoo_bar\n\n\tbaz_qux \n"},
		{KebabCase, "\tfoo-bar\n\n\tbaz-qux \n"},
		{CamelCase, "\tfooBar\n\n\tbazQux \n"},
		{PascalCase, "\tFooBar\n\n\tBazQux \n"},
	} {
		ct := newEditorTest(t, "", "[\tfoo bar\n\n\tbazQux \n]end")
		ct.run(tc.cmd)
		ct.want("[" + tc.want + "]end")
	}
}
