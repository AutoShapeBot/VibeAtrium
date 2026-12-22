package templates

import _ "embed"

//go:embed appform-v1.0.docx
var AppFormV1 []byte

// AppForm returns the built-in application form template bytes.
func AppForm() []byte { return AppFormV1 }
