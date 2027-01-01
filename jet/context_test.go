package jet

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_Render_ContextBinding(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "context.jet"), []byte(`{{ .Title }}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "page.jet"), []byte(`P{{ .Title }}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "layout.jet"), []byte(`L[{{ embed() }}]L`), 0o600))

	engine := New(dir, ".jet")
	var buf bytes.Buffer
	require.NoError(t, engine.Render(&buf, "context", map[string]interface{}{"Title": "Hello"}))
	require.Equal(t, "Hello", buf.String())

	type viewData struct {
		Title string
	}
	buf.Reset()
	require.NoError(t, engine.Render(&buf, "context", viewData{Title: "Struct"}))
	require.Equal(t, "Struct", buf.String())

	buf.Reset()
	require.NoError(t, engine.Render(&buf, "page", map[string]interface{}{"Title": "Hello"}, "layout"))
	require.Equal(t, "L[PHello]L", buf.String())
}
