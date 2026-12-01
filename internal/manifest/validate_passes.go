package manifest

import (
	"fmt"

	"crucible/internal/engine"
)

// checkPasses checks stages, detailers and the binds that reach into them.
func checkPasses(is *Issues, m *Manifest) {
	prev := 0
	for i, st := range m.Stages {
		base := fmt.Sprintf("/stages/%d", i)
		last := i == len(m.Stages)-1
		switch {
		case st.UntilStep < 0:
			is.add(Error, base+"/until_step", "until_step can't be negative")
		case st.UntilStep == 0 && !last:
			is.add(Error, base+"/until_step", "only the last stage may run to the end (until_step 0)")
		case st.UntilStep != 0 && st.UntilStep <= prev:
			is.add(Error, base+"/until_step", "stages must end at increasing steps (%d follows %d)", st.UntilStep, prev)
		}
		prev = st.UntilStep
		if st.SampleMethod != "" {
			if msg := badChoice(m.Backend, "sample_method", st.SampleMethod); msg != "" {
				is.add(Error, base+"/sample_method", "%s", msg)
			}
		}
	}
	for i, d := range m.Detailers {
		base := fmt.Sprintf("/detailers/%d", i)
		if m.Backend == "torch" {
			is.add(Error, base, "detailers run on stable-diffusion.cpp only; remove them or use the stable-diffusion.cpp backend")
		}
		if _, ok := m.Components.DetectorByID(d.Detector); !ok {
			is.add(Error, base+"/detector", "%q isn't in components.detectors", d.Detector)
		}
		for field, v := range map[string]string{"sample_method": d.SampleMethod, "scheduler": d.Scheduler} {
			if v != "" {
				if msg := badChoice(m.Backend, field, v); msg != "" {
					is.add(Error, base+"/"+field, "%s", msg)
				}
			}
		}
		if d.Strength < 0 || d.Strength > 1 {
			is.add(Error, base+"/strength", "strength is between 0 and 1")
		}
		if d.Confidence < 0 || d.Confidence > 1 {
			is.add(Error, base+"/confidence", "confidence is between 0 and 1")
		}
	}
	ids := map[string]bool{}
	for i, d := range m.Components.Detectors {
		if ids[d.ID] {
			is.add(Error, fmt.Sprintf("/components/detectors/%d/id", i), "detector id %q is used twice", d.ID)
		}
		ids[d.ID] = true
		checkFileRefs(is, fmt.Sprintf("/components/detectors/%d", i), detectorPath(d), d.Download, nil)
	}
	check := func(ptr, bind string) {
		list, n, _, ok := engine.PassBind(bind)
		if !ok {
			return
		}
		count := len(m.Stages)
		if list == "detailers" {
			count = len(m.Detailers)
		}
		if n >= count {
			is.add(Error, ptr, "%q: the manifest has %d %s", bind, count, list)
		}
	}
	for i, in := range m.Inputs {
		for _, b := range in.Bind {
			check(fmt.Sprintf("/inputs/%d/bind", i), b)
		}
	}
	for k := range m.Fixed {
		check("/fixed/"+k, k)
	}
}

func detectorPath(d Detector) PathSpec {
	if d.Path == "" {
		return PathSpec{}
	}
	return File(d.Path)
}
