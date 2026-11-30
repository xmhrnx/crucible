package store

import "encoding/json"

// equalish compares two form values by their JSON form.
func equalish(a, b any) bool {
	ja, err1 := json.Marshal(a)
	jb, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && string(ja) == string(jb)
}
