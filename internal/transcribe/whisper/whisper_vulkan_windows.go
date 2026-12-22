//go:build vulkan

package whisper

// Sous Windows, le pilote Vulkan est chargé au lancement s'il existe, au lieu
// d'être lié : le même notium-bg.exe démarre ainsi sur un poste sans carte
// graphique compatible, et transcrit alors avec le processeur.
//
// ggml tire presque toutes les fonctions du pilote de vkGetInstanceProcAddr et
// n'en appelle que trois autres directement. Une nouvelle version de
// whisper.cpp qui en appellerait davantage ferait échouer l'édition de liens :
// les ajouter alors ici.

/*
#include <stdint.h>
#include <stdlib.h>
#include <windows.h>

typedef void (*notium_vk_function)(void);

static HMODULE notium_vk_dll = NULL;

static int notium_vk_prepare(void) {
	// Dossier système seulement : le pilote y est, et une DLL posée ailleurs
	// n'est jamais chargée.
	notium_vk_dll = LoadLibraryExW(L"vulkan-1.dll", NULL, LOAD_LIBRARY_SEARCH_SYSTEM32);
	if (notium_vk_dll != NULL && GetProcAddress(notium_vk_dll, "vkGetPhysicalDeviceFeatures2") != NULL) {
		return 1;
	}
	// Lue par ggml, qui n'essaie alors pas Vulkan : les fonctions ci-dessous
	// ne sont pas appelées.
	_putenv("GGML_DISABLE_VULKAN=1");
	return 0;
}

#define NOTIUM_VK(type, name) ((type) (void *) GetProcAddress(notium_vk_dll, name))

notium_vk_function vkGetInstanceProcAddr(void * instance, const char * name) {
	return NOTIUM_VK(notium_vk_function (*)(void *, const char *), "vkGetInstanceProcAddr")(instance, name);
}

notium_vk_function vkGetDeviceProcAddr(void * device, const char * name) {
	return NOTIUM_VK(notium_vk_function (*)(void *, const char *), "vkGetDeviceProcAddr")(device, name);
}

void vkGetPhysicalDeviceFeatures2(void * device, void * features) {
	NOTIUM_VK(void (*)(void *, void *), "vkGetPhysicalDeviceFeatures2")(device, features);
}

void vkCmdCopyBuffer(void * commands, uint64_t from, uint64_t to, uint32_t count, const void * regions) {
	NOTIUM_VK(void (*)(void *, uint64_t, uint64_t, uint32_t, const void *), "vkCmdCopyBuffer")(commands, from, to, count, regions);
}
*/
import "C"

func init() { C.notium_vk_prepare() }
