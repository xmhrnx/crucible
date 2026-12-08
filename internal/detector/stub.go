package detector

import (
	"errors"
	"fmt"

	"github.com/nlpodyssey/gopickle/types"
)

// stubClass stands in for a Python class the checkpoint names but Go
// doesn't have (Ultralytics' modules, torch.nn layers, argparse-like
// namespaces). Instances keep their pickled state for the walk.
type stubClass struct {
	Module, Name string
}

// object is an instance of a stubbed class.
type object struct {
	Class *stubClass
	Args  []any
	State map[string]any
}

func (c *stubClass) PyNew(args ...any) (any, error) {
	return &object{Class: c, Args: args, State: map[string]any{}}, nil
}

func (c *stubClass) Call(args ...any) (any, error) { return c.PyNew(args...) }

func (o *object) PyDictSet(key, value any) error {
	k, ok := key.(string)
	if !ok {
		return fmt.Errorf("%s.%s: attribute name %v isn't a string", o.Class.Module, o.Class.Name, key)
	}
	o.State[k] = value
	return nil
}

func (o *object) PySetAttr(key string, value any) error {
	o.State[key] = value
	return nil
}

// PySetState takes a dict, or the (dict, slots) pair of classes with
// __slots__.
func (o *object) PySetState(state any) error {
	if t, ok := state.(*types.Tuple); ok && t.Len() == 2 {
		if err := o.setDict(t.Get(0)); err != nil {
			return err
		}
		return o.setDict(t.Get(1))
	}
	return o.setDict(state)
}

func (o *object) setDict(state any) error {
	switch d := state.(type) {
	case *types.Dict:
		for _, e := range *d {
			if err := o.PyDictSet(e.Key, e.Value); err != nil {
				return err
			}
		}
	case *types.OrderedDict:
		for _, e := range d.Map {
			if err := o.PyDictSet(e.Key, e.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

// passFirst returns its first argument: torch._utils._rebuild_parameter
// wraps a tensor in a Parameter, which is the tensor for a conversion.
type passFirst struct{}

func (passFirst) Call(args ...any) (any, error) {
	if len(args) == 0 {
		return nil, errors.New("_rebuild_parameter without arguments")
	}
	return args[0], nil
}

// findClass resolves the classes a checkpoint names. It never runs Python
// code: unknown classes become stubs that only record their state.
func findClass(module, name string) (any, error) {
	switch module + "." + name {
	case "torch._utils._rebuild_parameter", "torch._utils._rebuild_parameter_with_state":
		return passFirst{}, nil
	}
	return &stubClass{Module: module, Name: name}, nil
}
