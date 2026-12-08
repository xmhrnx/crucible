// Package detector converts Ultralytics YOLOv8 detection checkpoints (.pt)
// to the safetensors layout stable-diffusion.cpp's ADetailer loads, as its
// scripts/convert_yolov8_to_safetensors.py does, without Python: the
// checkpoint's pickle is read with stub classes (no code runs) and the
// batch norms are folded into the convolutions here.
package detector

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/nlpodyssey/gopickle/pickle"
	"github.com/nlpodyssey/gopickle/pytorch"
	"github.com/nlpodyssey/gopickle/types"
)

// InputSize is the detector input size written to the metadata.
const InputSize = 640

// ErrNotDetection marks a checkpoint that isn't a YOLOv8 detection model
// (segmentation, pose, YOLOv9 …).
var ErrNotDetection = errors.New("only YOLOv8 detection checkpoints can be converted")

// Info describes a converted detector.
type Info struct {
	Classes []string
	Tensors int
}

// Convert reads a YOLOv8 .pt checkpoint and writes the safetensors file.
func Convert(in, out string) (Info, error) {
	raw, err := pytorch.LoadWithUnpickler(in, func(r io.Reader) pickle.Unpickler {
		u := pickle.NewUnpickler(r)
		u.FindClass = findClass
		return u
	})
	if err != nil {
		return Info{}, fmt.Errorf("reading %s: %w", in, err)
	}
	model, err := detectionModel(raw)
	if err != nil {
		return Info{}, err
	}
	layers, ok := children(model)["model"]
	if !ok {
		return Info{}, fmt.Errorf("%w: no layer list", ErrNotDetection)
	}
	head, nc, regMax, err := detectHead(layers)
	if err != nil {
		return Info{}, err
	}
	tensors := map[string]tensor{}
	if err := collect(layers, "model", tensors); err != nil {
		return Info{}, err
	}
	for _, req := range []string{"model.0.conv.weight", head + ".cv2.0.2.weight", head + ".cv3.0.2.weight"} {
		if _, ok := tensors[req]; !ok {
			return Info{}, fmt.Errorf("%w: %s is missing", ErrNotDetection, req)
		}
	}
	names := classNames(model)
	namesJSON, _ := json.Marshal(namesMap(names))
	meta := map[string]string{
		"format":             "pt",
		"yolov8.variant":     "detect",
		"yolov8.input_size":  strconv.Itoa(InputSize),
		"yolov8.num_classes": strconv.Itoa(nc),
		"yolov8.reg_max":     strconv.Itoa(regMax),
		"yolov8.names":       string(namesJSON),
	}
	if err := writeSafetensors(out, tensors, meta); err != nil {
		return Info{}, err
	}
	return Info{Classes: names, Tensors: len(tensors)}, nil
}

// detectionModel picks the network from the checkpoint dict, as
// Ultralytics does: the EMA weights when present, else the model.
func detectionModel(raw any) (*object, error) {
	d, ok := raw.(*types.Dict)
	if !ok {
		if o, ok := raw.(*object); ok {
			return o, nil
		}
		return nil, fmt.Errorf("%w: the file holds a %T, not a checkpoint", ErrNotDetection, raw)
	}
	for _, key := range []string{"ema", "model"} {
		if v, ok := d.Get(key); ok {
			if o, ok := v.(*object); ok {
				return o, nil
			}
		}
	}
	return nil, fmt.Errorf("%w: no model in the checkpoint", ErrNotDetection)
}

// detectHead finds the last layer, which must be a plain Detect head.
func detectHead(layers *object) (string, int, int, error) {
	kids := orderedChildren(layers)
	if len(kids) == 0 {
		return "", 0, 0, fmt.Errorf("%w: empty layer list", ErrNotDetection)
	}
	last := kids[len(kids)-1]
	if last.obj.Class.Name != "Detect" {
		return "", 0, 0, fmt.Errorf("%w: its head is %s", ErrNotDetection, last.obj.Class.Name)
	}
	nc, regMax := intAttr(last.obj, "nc"), intAttr(last.obj, "reg_max")
	if nc <= 0 {
		return "", 0, 0, fmt.Errorf("%w: the head has no class count", ErrNotDetection)
	}
	if regMax <= 0 {
		regMax = 16
	}
	return "model." + last.name, nc, regMax, nil
}

type named struct {
	name string
	obj  *object
}

func orderedChildren(o *object) []named {
	mods, _ := o.State["_modules"].(*types.OrderedDict)
	if mods == nil {
		return nil
	}
	var out []named
	for el := mods.List.Front(); el != nil; el = el.Next() {
		e, ok := el.Value.(*types.OrderedDictEntry)
		if !ok {
			continue
		}
		k, _ := e.Key.(string)
		if c, ok := e.Value.(*object); ok {
			out = append(out, named{k, c})
		}
	}
	return out
}

func children(o *object) map[string]*object {
	out := map[string]*object{}
	for _, c := range orderedChildren(o) {
		out[c.name] = c.obj
	}
	return out
}

func params(o *object) map[string]*pytorch.Tensor {
	out := map[string]*pytorch.Tensor{}
	for _, key := range []string{"_parameters", "_buffers"} {
		d, _ := o.State[key].(*types.OrderedDict)
		if d == nil {
			continue
		}
		for k, e := range d.Map {
			name, isStr := k.(string)
			if t, ok := e.Value.(*pytorch.Tensor); ok && isStr {
				out[name] = t
			}
		}
	}
	return out
}

// collect walks the modules like state_dict() after fuse(): a Conv's
// convolution takes its batch norm, the DFL's fixed convolution and the
// batch norms themselves are left out.
func collect(o *object, prefix string, out map[string]tensor) error {
	kids := children(o)
	if conv, bn := kids["conv"], kids["bn"]; conv != nil && bn != nil {
		t, err := fuse(conv, bn, prefix)
		if err != nil {
			return err
		}
		out[prefix+".conv.weight"], out[prefix+".conv.bias"] = t[0], t[1]
		for name, c := range kids {
			if name != "conv" && name != "bn" {
				if err := collect(c, prefix+"."+name, out); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if o.Class.Name == "DFL" {
		return nil
	}
	for name, t := range params(o) {
		if name != "weight" && name != "bias" {
			continue
		}
		v, shape, err := floats(t)
		if err != nil {
			return fmt.Errorf("%s.%s: %w", prefix, name, err)
		}
		out[prefix+"."+name] = tensor{data: v, shape: shape, half: name == "weight"}
	}
	for name, c := range kids {
		if err := collect(c, prefix+"."+name, out); err != nil {
			return err
		}
	}
	return nil
}

// fuse folds a batch norm into the convolution before it:
// w' = w·γ/√(var+ε), b' = β + (b − mean)·γ/√(var+ε).
func fuse(conv, bn *object, prefix string) ([2]tensor, error) {
	cp, bp := params(conv), params(bn)
	w, wShape, err := floats(cp["weight"])
	if err != nil {
		return [2]tensor{}, fmt.Errorf("%s.conv.weight: %w", prefix, err)
	}
	var fields [4][]float32
	for i, k := range []string{"weight", "bias", "running_mean", "running_var"} {
		v, _, err := floats(bp[k])
		if err != nil {
			return [2]tensor{}, fmt.Errorf("%s.bn.%s: %w", prefix, k, err)
		}
		fields[i] = v
	}
	gamma, beta, mean, variance := fields[0], fields[1], fields[2], fields[3]
	eps := floatAttr(bn, "eps", 1e-3)
	outC := wShape[0]
	if len(gamma) != outC || len(beta) != outC || len(mean) != outC || len(variance) != outC {
		return [2]tensor{}, fmt.Errorf("%s: batch norm size doesn't match the convolution", prefix)
	}
	var bias []float32
	if b, ok := cp["bias"]; ok {
		bias, _, err = floats(b)
		if err != nil {
			return [2]tensor{}, fmt.Errorf("%s.conv.bias: %w", prefix, err)
		}
	}
	per := len(w) / outC
	fw := make([]float32, len(w))
	fb := make([]float32, outC)
	for c := range outC {
		scale := float64(gamma[c]) / math.Sqrt(float64(variance[c])+eps)
		for i := range per {
			fw[c*per+i] = float32(float64(w[c*per+i]) * scale)
		}
		b := 0.0
		if bias != nil {
			b = float64(bias[c])
		}
		fb[c] = float32(float64(beta[c]) + (b-float64(mean[c]))*scale)
	}
	return [2]tensor{{data: fw, shape: wShape, half: true}, {data: fb, shape: []int{outC}}}, nil
}

func intAttr(o *object, key string) int {
	switch v := o.State[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	}
	return 0
}

func floatAttr(o *object, key string, def float64) float64 {
	switch v := o.State[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return def
}

// classNames reads the model's names attribute: a dict of index → name,
// or a list.
func classNames(model *object) []string {
	var out []string
	switch v := model.State["names"].(type) {
	case *types.Dict:
		idx := map[int]string{}
		for _, e := range *v {
			if i, ok := e.Key.(int); ok {
				idx[i] = fmt.Sprint(e.Value)
			}
		}
		keys := make([]int, 0, len(idx))
		for k := range idx {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		for _, k := range keys {
			out = append(out, idx[k])
		}
	case *types.List:
		for _, x := range *v {
			out = append(out, fmt.Sprint(x))
		}
	}
	return out
}

func namesMap(names []string) map[string]string {
	m := make(map[string]string, len(names))
	for i, n := range names {
		m[strconv.Itoa(i)] = n
	}
	return m
}

// floats returns a contiguous tensor's values as float32 and its shape.
func floats(t *pytorch.Tensor) ([]float32, []int, error) {
	if t == nil {
		return nil, nil, errors.New("missing")
	}
	n := 1
	for _, s := range t.Size {
		n *= s
	}
	if !contiguous(t) {
		return nil, nil, fmt.Errorf("non-contiguous tensor %v/%v", t.Size, t.Stride)
	}
	var src []float32
	switch s := t.Source.(type) {
	case *pytorch.HalfStorage:
		src = s.Data
	case *pytorch.FloatStorage:
		src = s.Data
	case *pytorch.BFloat16Storage:
		src = s.Data
	case *pytorch.DoubleStorage:
		src = make([]float32, len(s.Data))
		for i, v := range s.Data {
			src[i] = float32(v)
		}
	default:
		return nil, nil, fmt.Errorf("unsupported storage %T", t.Source)
	}
	if t.StorageOffset+n > len(src) {
		return nil, nil, errors.New("tensor runs past its storage")
	}
	return src[t.StorageOffset : t.StorageOffset+n], append([]int(nil), t.Size...), nil
}

func contiguous(t *pytorch.Tensor) bool {
	expect := 1
	for i, v := range slices.Backward(t.Size) {
		if v != 1 && t.Stride[i] != expect {
			return false
		}
		expect *= v
	}
	return true
}

// IsDetectorName reports a file name that looks like an Ultralytics
// detector (face_yolov8n.pt, hand_yolov8s.pt …).
func IsDetectorName(name string) bool {
	n := strings.ToLower(name)
	return strings.HasSuffix(n, ".pt") && strings.Contains(n, "yolo")
}
