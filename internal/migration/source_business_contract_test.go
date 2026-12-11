package migration

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/future-props-lab/presentation-workshop/internal/document"
)

func TestPresentationPinnedSourceReferencesPureOracle(t *testing.T) {
	root, e := filepath.Abs("../../maintenance/reference-python/python/fpl_presentation")
	if e != nil {
		t.Fatal(e)
	}
	for path, want := range map[string]string{"business/asset_references.py": "14a611f530cd4689407bcddd57ca8dc9b351b7472e12272e86524552efc5270b", "business/templates/schema.py": "c9b852f27fcdf41d74c65b36f4a4bcd2ee495d8a5c1e065fb92bf8bc36fc1044"} {
		raw, e := os.ReadFile(filepath.Join(root, path))
		if e != nil || hashString(raw) != want {
			t.Fatal("Source oracle changed", path)
		}
	}
	// Normalize with the existing provider model, whose full DTO goldens remain
	// independently tested in internal/document. The Python oracle below runs
	// only original reference selection/effective-template functions on these
	// complete values; its small attribute wrapper does not fake Pydantic checks.
	q, db := sourceFixture(t)
	_ = q
	presentationRows(t, db)
	var raw string
	if e = db.QueryRow(`SELECT document FROM presentation_projects WHERE id='project-a'`).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	inputs := [][]byte{[]byte(raw), []byte(rawJSON(t, docValue("plain")))}
	template, e := document.TemplateDocument(templateValue(t), "template")
	if e != nil {
		t.Fatal(e)
	}
	rawTemplate, _ := template.JSON()
	inputs = append(inputs, rawTemplate)
	docs := []map[string]any{}
	want := []map[string][]string{}
	for _, raw := range inputs {
		d, e := document.Normalize(raw)
		if e != nil {
			t.Fatal(e)
		}
		refs, e := d.References()
		if e != nil {
			t.Fatal(e)
		}
		docs = append(docs, d.Value)
		want = append(want, refs)
	}
	script := `
import ast,json,sys
from pathlib import Path
from copy import deepcopy
class N:
 def __init__(self,d):
  self.raw=deepcopy(d)
  for k,v in d.items():
   setattr(self,k,{a:N(b) for a,b in v.items()} if k=="layouts" else wrap(v))
 def model_dump(self):return deepcopy(self.raw)
 @staticmethod
 def model_validate(d):return N(d)
def wrap(v):
 if isinstance(v,dict):return N(v)
 if isinstance(v,list):return [wrap(x) for x in v]
 return v
ns={"TemplateBinding":N,"TemplateOverrides":N,"TemplateDefinition":N}
root=Path(sys.argv[1])
for path,name in [("business/templates/schema.py","effective_template"),("business/asset_references.py","document_references")]:
 tree=ast.parse((root/path).read_text());nodes=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name==name];assert len(nodes)==1
 exec(compile(ast.Module(body=nodes,type_ignores=[]),path,"exec"),ns)
print(json.dumps([{k:sorted(v) for k,v in ns["document_references"](N(d)).items()} for d in json.load(sys.stdin)]))
`
	cmd := exec.Command("python3", "-I", "-c", script, root)
	cmd.Env = []string{"PATH=/usr/bin:/bin:/usr/local/bin:/opt/homebrew/bin", "PYTHONDONTWRITEBYTECODE=1"}
	input, _ := json.Marshal(docs)
	cmd.Stdin = bytes.NewReader(input)
	out, e := cmd.Output()
	if e != nil {
		t.Fatal("pure Source oracle", e)
	}
	var got []map[string][]string
	if e = json.Unmarshal(out, &got); e != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("Source reference mismatch", e)
	}
}
func TestPresentationSourceReaderFailsClosed(t *testing.T) {
	for _, scenario := range []string{"db_sha", "manifest_sha", "wal", "cancel", "late_cancel", "late_replace"} {
		t.Run(scenario, func(t *testing.T) {
			q, db := sourceFixture(t)
			presentationRows(t, db)
			q = freezeFixture(t, q, db)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch scenario {
			case "db_sha":
				q.Database.SHA256 = strings.Repeat("a", 64)
			case "manifest_sha":
				q.Manifest.SHA256 = strings.Repeat("b", 64)
			case "wal":
				os.WriteFile(q.Database.Path+"-wal", []byte("unfrozen"), 0600)
			case "cancel":
				cancel()
			}
			s, e := ReadSourceBusiness(ctx, SourceBusinessReader(), q, "owner-a", func(SourceBusinessFact) error {
				if scenario == "late_cancel" {
					cancel()
				}
				if scenario == "late_replace" {
					b, _ := os.ReadFile(q.Database.Path)
					p := q.Database.Path + ".replacement"
					os.WriteFile(p, b, 0400)
					if e := os.Rename(p, q.Database.Path); e != nil {
						t.Fatal(e)
					}
				}
				return nil
			})
			if e == nil || s.SourceAttested {
				t.Fatal("uncertain source attested")
			}
		})
	}
}
