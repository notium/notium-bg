// Inclus d'office quand whisper.cpp est compilé pour Windows (build.sh,
// CIBLE=windows) : ggml demande à Windows de ne pas brider ses fils de
// calcul, avec des déclarations absentes des en-têtes de mingw-w64 11
// (Ubuntu 24.04). Valeurs de la documentation de SetThreadInformation.
#ifndef NOTIUM_MINGW_H
#define NOTIUM_MINGW_H
#if defined(_WIN32) && !defined(__ASSEMBLER__)
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#ifndef THREAD_POWER_THROTTLING_CURRENT_VERSION
#define THREAD_POWER_THROTTLING_CURRENT_VERSION 1
#define THREAD_POWER_THROTTLING_EXECUTION_SPEED 0x1
typedef struct _THREAD_POWER_THROTTLING_STATE {
	ULONG Version;
	ULONG ControlMask;
	ULONG StateMask;
} THREAD_POWER_THROTTLING_STATE;
#endif
#endif
#endif
