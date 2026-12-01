#ifndef CRUCIBLE_SDLOAD_H
#define CRUCIBLE_SDLOAD_H
#include "stable-diffusion.h"
// crucible_sd_open loads stable-diffusion.cpp's shared library from dir.
// It returns 0 and writes a message to err when it can't.
int crucible_sd_open(const char* dir, char* err, int errlen);
#endif
