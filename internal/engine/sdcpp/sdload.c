// Loads stable-diffusion.cpp's shared library at run time and forwards the
// API functions the backend uses to it. Loading instead of linking lets the
// app use the project's prebuilt releases (MSVC + CUDA on Windows, Metal on
// macOS), which a cgo link with MinGW or a static archive could not.
#include <stdio.h>
#include <string.h>

#include "sdload.h"

#ifdef _WIN32
#include <windows.h>
#include <direct.h>
typedef HMODULE lib_t;
#define LIB_NAME "stable-diffusion.dll"
#else
#include <dlfcn.h>
#include <unistd.h>
typedef void* lib_t;
#ifdef __APPLE__
#define LIB_NAME "libstable-diffusion.dylib"
#else
#define LIB_NAME "libstable-diffusion.so"
#endif
#endif

#define SD_FUNCS(X)                                                                                              \
    X(void, sd_cancel_generation, (sd_ctx_t * a, enum sd_cancel_mode_t b), (a, b))                               \
    X(const char*, sd_commit, (void), ())                                                                        \
    X(sd_status_t, sd_ctx_create, (const sd_ctx_opt_t* a, sd_ctx_t** b), (a, b))                                 \
    X(void, sd_ctx_free, (sd_ctx_t * a), (a))                                                                    \
    X(sd_ctx_opt_t*, sd_ctx_opt_create, (void), ())                                                              \
    X(bool, sd_ctx_supports_image_generation, (const sd_ctx_t* a), (a))                                          \
    X(sd_status_t, sd_generate_image, (sd_ctx_t * a, const sd_img_gen_opt_t* b, sd_result_t** c), (a, b, c))     \
    X(const char*, sd_get_last_error, (void), ())                                                                \
    X(const char*, sd_get_model_version_name, (const sd_ctx_t* a), (a))                                          \
    X(int32_t, sd_get_num_physical_cores, (), ())                                                                \
    X(sd_img_gen_opt_t*, sd_img_gen_opt_create, (void), ())                                                      \
    X(size_t, sd_list_devices, (char* a, size_t b), (a, b))                                                      \
    X(void, sd_opt_free, (sd_opt_t * a), (a))                                                                    \
    X(sd_status_t, sd_opt_set_bool, (sd_opt_t * a, const char* b, bool c), (a, b, c))                            \
    X(sd_status_t, sd_opt_set_float, (sd_opt_t * a, const char* b, double c), (a, b, c))                         \
    X(sd_status_t, sd_opt_set_floats, (sd_opt_t * a, const char* b, const float* c, size_t d), (a, b, c, d))     \
    X(sd_status_t, sd_opt_set_int, (sd_opt_t * a, const char* b, int64_t c), (a, b, c))                          \
    X(sd_status_t, sd_opt_set_loras, (sd_opt_t * a, const char* b, const sd_lora_t* c, size_t d), (a, b, c, d))  \
    X(sd_status_t, sd_opt_set_string, (sd_opt_t * a, const char* b, const char* c), (a, b, c))                   \
    X(sd_status_t, sd_opt_set_tensor, (sd_opt_t * a, const char* b, const sd_tensor_t* c), (a, b, c))            \
    X(sd_status_t, sd_opt_set_tensors, (sd_opt_t * a, const char* b, const sd_tensor_t* const* c, size_t d),     \
      (a, b, c, d))                                                                                              \
    X(void, sd_result_free, (sd_result_t * a), (a))                                                              \
    X(const sd_tensor_t*, sd_result_get_image, (const sd_result_t* a, size_t b), (a, b))                         \
    X(size_t, sd_result_get_image_count, (const sd_result_t* a), (a))                                            \
    X(size_t, sd_tensor_byte_size, (const sd_tensor_t* a), (a))                                                  \
    X(sd_tensor_t*, sd_tensor_create, (sd_tensor_type_t a, size_t b, const int64_t* c, const void* d, size_t e), \
      (a, b, c, d, e))                                                                                           \
    X(const void*, sd_tensor_data, (const sd_tensor_t* a), (a))                                                  \
    X(int64_t, sd_tensor_dim, (const sd_tensor_t* a, size_t b), (a, b))                                          \
    X(void, sd_tensor_free, (sd_tensor_t * a), (a))                                                              \
    X(size_t, sd_tensor_rank, (const sd_tensor_t* a), (a))                                                       \
    X(sd_tensor_type_t, sd_tensor_type, (const sd_tensor_t* a), (a))                                             \
    X(void, sd_set_generation_progress_callback, (sd_ctx_t * a, sd_generation_progress_cb_t b, void* c),         \
      (a, b, c))                                                                                                 \
    X(void, sd_set_log_callback, (sd_log_cb_t a, void* b), (a, b))                                               \
    X(sd_status_t, sd_set_preview_callback, (sd_preview_cb_t a, const char* b, int c, bool d, bool e, void* f),  \
      (a, b, c, d, e, f))                                                                                        \
    X(void, sd_set_progress_callback, (sd_progress_cb_t a, void* b), (a, b))

#define DECLARE_PTR(ret, name, params, args) static ret(*p_##name) params;
SD_FUNCS(DECLARE_PTR)

#define FORWARD(ret, name, params, args) \
    ret name params { return p_##name args; }
SD_FUNCS(FORWARD)

static lib_t lib;

static void* sym(const char* name) {
#ifdef _WIN32
    return (void*)GetProcAddress(lib, name);
#else
    return dlsym(lib, name);
#endif
}

int crucible_sd_open(const char* dir, char* err, int errlen) {
    if (lib) {
        return 1;
    }
    char path[4096];
    snprintf(path, sizeof path, "%s/%s", dir, LIB_NAME);
#ifdef _WIN32
    // The library's own DLLs (ggml, CUDA runtime) sit next to it.
    lib = LoadLibraryExA(path, NULL, LOAD_WITH_ALTERED_SEARCH_PATH);
    if (!lib) {
        snprintf(err, errlen, "can't load %s (Windows error %lu)", path, GetLastError());
        return 0;
    }
#else
    lib = dlopen(path, RTLD_NOW | RTLD_LOCAL);
    if (!lib) {
        snprintf(err, errlen, "%s", dlerror());
        return 0;
    }
#endif
#define RESOLVE(ret, name, params, args)                                              \
    p_##name = (ret(*) params)sym(#name);                                              \
    if (!p_##name) {                                                                   \
        snprintf(err, errlen, "%s has no %s: it doesn't match this app's version", path, #name); \
        return 0;                                                                      \
    }
    SD_FUNCS(RESOLVE)

    // Builds with loadable ggml backends (the Windows CUDA release) look
    // for them in the working directory and next to the executable. Load
    // them now from the library's folder; sd.cpp skips its own search once
    // devices are registered.
    char cwd[4096];
#ifdef _WIN32
    if (_getcwd(cwd, sizeof cwd) && _chdir(dir) == 0) {
        p_sd_list_devices(NULL, 0);
        _chdir(cwd);
    }
#else
    if (getcwd(cwd, sizeof cwd) && chdir(dir) == 0) {
        p_sd_list_devices(NULL, 0);
        if (chdir(cwd) != 0) {
        }
    }
#endif
    return 1;
}
