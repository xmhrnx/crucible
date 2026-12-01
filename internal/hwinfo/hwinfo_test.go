package hwinfo

import "testing"

func TestFromLog(t *testing.T) {
	var in Info
	if !in.FromLog("  Device 0: NVIDIA GeForce RTX 5070, compute capability 12.0, VMM: yes, VRAM: 12199 MiB") ||
		in.GPU != "NVIDIA GeForce RTX 5070" || in.VRAM != 12199<<20 || in.Accelerator != "cuda" {
		t.Fatalf("cuda: %+v", in)
	}
	in = Info{}
	if !in.FromLog("ggml_metal_device_init: recommendedMaxWorkingSetSize  = 40200.90 MB") || in.VRAM/(1<<20) != 40200 {
		t.Fatalf("metal: %+v", in)
	}
	if MetalBudget(16*GB) != 16*GB*2/3 {
		t.Fatal("budget")
	}
	t.Logf("this machine: %+v", Detect())
}
