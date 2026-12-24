package apextest

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestZZCompare(t *testing.T) {
	list, err := os.ReadFile("testdata/zzreq/list.txt")
	if err != nil {
		t.Skip("no list")
	}
	cache := newConformanceProjectCache(t)
	for _, entry := range strings.Fields(string(list)) {
		name, api, _ := strings.Cut(entry, "@")
		out := map[string]string{}
		for _, suite := range Run(cache.index(t, api, capturedProjectFiles(t, "testdata/zzreq/"+name, api)), Options{NoDiskCache: true, Parallelism: 4}).Suites {
			for _, result := range suite.Cases {
				out[result.MethodName] = "<passed>"
				if result.Problem != nil {
					out[result.MethodName] = result.Problem.Message
				}
			}
		}
		data, _ := json.Marshal(out)
		var packed bytes.Buffer
		w := gzip.NewWriter(&packed)
		_, _ = w.Write(data)
		_ = w.Close()
		text := base64.StdEncoding.EncodeToString(packed.Bytes())
		for i := 0; i < len(text); i += 3000 {
			fmt.Printf("ZZ %s %d %s\n", entry, i/3000, text[i:min(i+3000, len(text))])
		}
	}
}
