#include "stable-diffusion.h"
#include "_cgo_export.h"

static void crucible_log(enum sd_log_level_t level, const char* text, void* data) {
    goLog((int)level, (char*)text);
}

static void crucible_progress(const sd_generation_progress_t* p, void* data) {
    goProgress((char*)p->stage, (char*)p->detail, (char*)p->unit, (long long)p->completed, (long long)p->total);
}

static void crucible_preview(int step, int frame_count, const sd_tensor_t* const* frames, bool is_noisy, void* data) {
    if (frame_count > 0) {
        goPreview(step, (sd_tensor_t*)frames[0]);
    }
}

static void crucible_dgl_preview(const sd_preview_info_t* info, int step, int frame_count, const sd_tensor_t* const* frames,
                                 bool is_noisy, void* data) {
    if (frame_count > 0) {
        goPreview(step, (sd_tensor_t*)frames[0]);
    }
}

void crucible_install_dgl_callbacks(sd_dgl_ctx_t* ctx) {
    sd_dgl_ctx_set_progress_callback(ctx, crucible_progress, NULL);
    sd_dgl_ctx_set_preview_callback(ctx, crucible_dgl_preview, "proj", 1, true, false, NULL);
}

/* A registered step callback stops sd.cpp from drawing its console
   progress bar; progress comes from the generation progress events. */
static void crucible_step(int step, int steps, float time, void* data) {}

void crucible_install_callbacks(sd_ctx_t* ctx) {
    sd_set_log_callback(crucible_log, NULL);
    sd_set_progress_callback(crucible_step, NULL);
    sd_set_generation_progress_callback(ctx, crucible_progress, NULL);
    sd_set_preview_callback(crucible_preview, "proj", 1, true, false, NULL);
}

void crucible_install_log(void) {
    sd_set_log_callback(crucible_log, NULL);
    sd_set_progress_callback(crucible_step, NULL);
}
