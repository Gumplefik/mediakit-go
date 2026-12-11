//go:build mediakit_trace

package trace

import (
	"fmt"
	"strings"
	"sync"
)

// Enabled reports whether this build includes trace instrumentation.
const Enabled = true

var tr struct {
	sync.Mutex
	on      bool
	records []string
	refs    map[string]map[uintptr]int
	roles   map[uintptr]string
}

// Start clears the records and ref numbering and starts recording.
func Start() {
	tr.Lock()
	defer tr.Unlock()
	tr.on = true
	tr.records = nil
	tr.refs = map[string]map[uintptr]int{}
}

// Stop stops recording and returns the records.
func Stop() []string {
	tr.Lock()
	defer tr.Unlock()
	tr.on = false
	return tr.records
}

// Mark records the phase marker "== name", without a role, so that a
// test can slice the records into phases. Test infrastructure only.
func Mark(name string) {
	tr.Lock()
	defer tr.Unlock()
	if tr.on {
		tr.records = append(tr.records, "== "+name)
	}
}

// Role names the calling OS thread; the caller must have locked it.
func Role(role string) { SetThreadRole(role) }

// SetThreadRole names the calling OS thread in the records.
func SetThreadRole(role string) {
	id := threadID()
	tr.Lock()
	if tr.roles == nil {
		tr.roles = map[uintptr]string{}
	}
	tr.roles[id] = role
	tr.Unlock()
}

// ClearThreadRole forgets the calling thread's role; a goroutine that exits
// while locked to its thread must call it, as thread ids can be reused.
func ClearThreadRole() {
	id := threadID()
	tr.Lock()
	delete(tr.roles, id)
	tr.Unlock()
}

// Call records a native call fn(args) under the calling thread's role.
func Call(fn string, args ...any) {
	id := threadID()
	tr.Lock()
	defer tr.Unlock()
	if !tr.on {
		return
	}
	role, ok := tr.roles[id]
	if !ok {
		role = "other"
	}
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = format(a)
	}
	tr.records = append(tr.records, fmt.Sprintf("%s: %s(%s)", role, fn, strings.Join(parts, ", ")))
}

// format must be called with tr locked.
func format(a any) string {
	switch a := a.(type) {
	case RefArg:
		return normalize(a)
	case GroupArg:
		parts := make([]string, len(a.args))
		for i, g := range a.args {
			parts[i] = format(g)
		}
		return a.name + "{" + strings.Join(parts, ",") + "}"
	default:
		return fmt.Sprintf("%v", a)
	}
}

// normalize must be called with tr locked.
func normalize(a RefArg) string {
	if a.v == 0 {
		return a.kind + "#nil"
	}
	m := tr.refs[a.kind]
	if m == nil {
		m = map[uintptr]int{}
		tr.refs[a.kind] = m
	}
	n, ok := m[a.v]
	if !ok {
		n = len(m) + 1
		m[a.v] = n
	}
	return fmt.Sprintf("%s#%d", a.kind, n)
}
