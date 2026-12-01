#ifndef CRUCIBLE_BRIDGE_H
#define CRUCIBLE_BRIDGE_H
#include "sdload.h"
void crucible_install_callbacks(sd_ctx_t* ctx);
void crucible_install_log(void);
void crucible_install_dgl_callbacks(sd_dgl_ctx_t* ctx);
#endif
