//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Vulkan is called through purego, without cgo: libvulkan.so.1, the
// loader, is opened once, its functions found with vkGetInstanceProcAddr
// and vkGetDeviceProcAddr, and every call goes through call, which takes
// its arguments as words. Vulkan takes no floats by value in the functions
// called here: they go in structs, which take pointers. Structs passed to
// Vulkan are declared below with the layout of vulkan_core.h on 64-bit
// systems, which is why the package builds for amd64 and arm64 alone;
// pointers in them are unsafe.Pointer, so that what they point to stays
// alive and in place while Vulkan reads it (call's uintptrescapes).

// call calls the Vulkan function fn, and returns what it returns: a
// VkResult in the low 32 bits, for most.
//
//go:uintptrescapes
func call(fn uintptr, args ...uintptr) uintptr {
	r, _, _ := purego.SyscallN(fn, args...)
	return r
}

// check returns an error for a VkResult below VK_SUCCESS.
func check(what string, r uintptr) error {
	if res := int32(r); res < 0 {
		return &vkError{what, res}
	}
	return nil
}

// vkError is a Vulkan function's failure.
type vkError struct {
	what string
	res  int32
}

func (e *vkError) Error() string {
	return fmt.Sprintf("vulkan: %s failed (%s)", e.what, resultName(e.res))
}

func resultName(r int32) string {
	switch r {
	case -1:
		return "out of host memory"
	case -2:
		return "out of device memory"
	case -3:
		return "initialization failed"
	case -4:
		return "device lost"
	case -5:
		return "memory map failed"
	case -6:
		return "layer not present"
	case -7:
		return "extension not present"
	case -8:
		return "feature not present"
	case -9:
		return "incompatible driver"
	case -11:
		return "format not supported"
	case -1000069000:
		return "out of pool memory"
	case -1000072003:
		return "invalid external handle"
	case -1000158000:
		return "invalid DRM format modifier plane layout"
	}
	return fmt.Sprint("VkResult ", r)
}

// cstr returns s as a C string.
func cstr(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

// gostr returns the C string in b.
func gostr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// loader holds libvulkan and its global functions.
var loader struct {
	once                  sync.Once
	err                   error
	getInstanceProcAddr   uintptr
	createInstance        uintptr
	enumerateInstanceVer  uintptr
	enumerateInstanceExts uintptr
}

// errNoVulkan is the error of a system without a Vulkan loader.
var errNoVulkan = errors.New("vulkan: no libvulkan.so.1")

// load opens libvulkan.so.1 once.
func load() error {
	l := &loader
	l.once.Do(func() {
		lib, err := purego.Dlopen("libvulkan.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			l.err = errNoVulkan
			return
		}
		if l.getInstanceProcAddr, err = purego.Dlsym(lib, "vkGetInstanceProcAddr"); err != nil || l.getInstanceProcAddr == 0 {
			l.err = errors.New("vulkan: libvulkan.so.1 has no vkGetInstanceProcAddr")
			return
		}
		l.createInstance = instanceProc(0, "vkCreateInstance")
		l.enumerateInstanceVer = instanceProc(0, "vkEnumerateInstanceVersion")
		l.enumerateInstanceExts = instanceProc(0, "vkEnumerateInstanceExtensionProperties")
		if l.createInstance == 0 || l.enumerateInstanceExts == 0 {
			l.err = errors.New("vulkan: the loader has no vkCreateInstance")
		}
	})
	return l.err
}

func instanceProc(instance uintptr, name string) uintptr {
	n := cstr(name)
	return call(loader.getInstanceProcAddr, instance, uintptr(unsafe.Pointer(n)))
}

// instanceFuncs are the functions of an instance.
type instanceFuncs struct {
	enumeratePhysicalDevices                uintptr
	getPhysicalDeviceProperties             uintptr
	getPhysicalDeviceFeatures2              uintptr
	getPhysicalDeviceQueueFamilyProperties  uintptr
	getPhysicalDeviceMemoryProperties       uintptr
	getPhysicalDeviceFormatProperties       uintptr
	getPhysicalDeviceFormatProperties2      uintptr
	getPhysicalDeviceImageFormatProperties2 uintptr
	enumerateDeviceExtensionProperties      uintptr
	// Vulkan 1.1's, for sync files: 0 without it.
	getPhysicalDeviceExternalSemaphoreProperties uintptr
	createDevice                                 uintptr
	getDeviceProcAddr                            uintptr
}

func (f *instanceFuncs) load(instance uintptr) error {
	for _, p := range []struct {
		fn   *uintptr
		name string
	}{
		{&f.enumeratePhysicalDevices, "vkEnumeratePhysicalDevices"},
		{&f.getPhysicalDeviceProperties, "vkGetPhysicalDeviceProperties"},
		{&f.getPhysicalDeviceFeatures2, "vkGetPhysicalDeviceFeatures2"},
		{&f.getPhysicalDeviceQueueFamilyProperties, "vkGetPhysicalDeviceQueueFamilyProperties"},
		{&f.getPhysicalDeviceMemoryProperties, "vkGetPhysicalDeviceMemoryProperties"},
		{&f.getPhysicalDeviceFormatProperties, "vkGetPhysicalDeviceFormatProperties"},
		{&f.getPhysicalDeviceFormatProperties2, "vkGetPhysicalDeviceFormatProperties2"},
		{&f.getPhysicalDeviceImageFormatProperties2, "vkGetPhysicalDeviceImageFormatProperties2"},
		{&f.enumerateDeviceExtensionProperties, "vkEnumerateDeviceExtensionProperties"},
		{&f.createDevice, "vkCreateDevice"},
		{&f.getDeviceProcAddr, "vkGetDeviceProcAddr"},
	} {
		if *p.fn = instanceProc(instance, p.name); *p.fn == 0 {
			return fmt.Errorf("vulkan: the instance has no %s", p.name)
		}
	}
	f.getPhysicalDeviceExternalSemaphoreProperties = instanceProc(instance, "vkGetPhysicalDeviceExternalSemaphoreProperties")
	return nil
}

// deviceFuncs are the functions of a device.
type deviceFuncs struct {
	destroyDevice, getDeviceQueue, queueSubmit, queueWaitIdle, deviceWaitIdle             uintptr
	allocateMemory, freeMemory, mapMemory, unmapMemory, flushMappedMemoryRanges           uintptr
	invalidateMappedMemoryRanges                                                          uintptr
	bindBufferMemory, bindImageMemory, getBufferMemoryRequirements                        uintptr
	getImageMemoryRequirements, getImageSubresourceLayout                                 uintptr
	createFence, destroyFence, resetFences, getFenceStatus, waitForFences                 uintptr
	createBuffer, destroyBuffer, createImage, destroyImage, createImageView               uintptr
	destroyImageView, createShaderModule, destroyShaderModule                             uintptr
	createPipelineCache, destroyPipelineCache, getPipelineCacheData                       uintptr
	createGraphicsPipelines, destroyPipeline, createPipelineLayout, destroyPipelineLayout uintptr
	createSampler, destroySampler, createDescriptorSetLayout, destroyDescriptorSetLayout  uintptr
	createDescriptorPool, destroyDescriptorPool, resetDescriptorPool                      uintptr
	allocateDescriptorSets, updateDescriptorSets                                          uintptr
	createCommandPool, destroyCommandPool, resetCommandPool, allocateCommandBuffers       uintptr
	beginCommandBuffer, endCommandBuffer                                                  uintptr
	cmdBindPipeline, cmdSetViewport, cmdSetScissor, cmdBindDescriptorSets, cmdDraw        uintptr
	cmdCopyBufferToImage, cmdCopyImage, cmdCopyImageToBuffer, cmdClearColorImage          uintptr
	cmdClearAttachments, cmdPipelineBarrier, cmdPushConstants                             uintptr
	cmdBeginRendering, cmdEndRendering                                                    uintptr

	// VK_KHR_external_memory_fd and VK_EXT_image_drm_format_modifier, for
	// DMA-BUFs: 0 without them.
	getMemoryFd, getImageDrmFormatModifierProperties uintptr
	// vkGetMemoryFdPropertiesKHR, for importing frames of video in
	// DMA-BUFs: 0 without it.
	getMemoryFdProperties uintptr
	// Semaphores and VK_KHR_external_semaphore_fd, for sync files: 0
	// without the extension.
	createSemaphore, destroySemaphore, getSemaphoreFd, importSemaphoreFd uintptr
}

func (f *deviceFuncs) load(getDeviceProcAddr, device uintptr, core13 bool) error {
	proc := func(name string) uintptr {
		n := cstr(name)
		return call(getDeviceProcAddr, device, uintptr(unsafe.Pointer(n)))
	}
	rendering := []string{"vkCmdBeginRenderingKHR", "vkCmdEndRenderingKHR"}
	if core13 {
		rendering = []string{"vkCmdBeginRendering", "vkCmdEndRendering"}
	}
	for _, p := range []struct {
		fn   *uintptr
		name string
	}{
		{&f.destroyDevice, "vkDestroyDevice"},
		{&f.getDeviceQueue, "vkGetDeviceQueue"},
		{&f.queueSubmit, "vkQueueSubmit"},
		{&f.queueWaitIdle, "vkQueueWaitIdle"},
		{&f.deviceWaitIdle, "vkDeviceWaitIdle"},
		{&f.allocateMemory, "vkAllocateMemory"},
		{&f.freeMemory, "vkFreeMemory"},
		{&f.mapMemory, "vkMapMemory"},
		{&f.unmapMemory, "vkUnmapMemory"},
		{&f.flushMappedMemoryRanges, "vkFlushMappedMemoryRanges"},
		{&f.invalidateMappedMemoryRanges, "vkInvalidateMappedMemoryRanges"},
		{&f.bindBufferMemory, "vkBindBufferMemory"},
		{&f.bindImageMemory, "vkBindImageMemory"},
		{&f.getBufferMemoryRequirements, "vkGetBufferMemoryRequirements"},
		{&f.getImageMemoryRequirements, "vkGetImageMemoryRequirements"},
		{&f.getImageSubresourceLayout, "vkGetImageSubresourceLayout"},
		{&f.createFence, "vkCreateFence"},
		{&f.destroyFence, "vkDestroyFence"},
		{&f.resetFences, "vkResetFences"},
		{&f.getFenceStatus, "vkGetFenceStatus"},
		{&f.waitForFences, "vkWaitForFences"},
		{&f.createBuffer, "vkCreateBuffer"},
		{&f.destroyBuffer, "vkDestroyBuffer"},
		{&f.createImage, "vkCreateImage"},
		{&f.destroyImage, "vkDestroyImage"},
		{&f.createImageView, "vkCreateImageView"},
		{&f.destroyImageView, "vkDestroyImageView"},
		{&f.createShaderModule, "vkCreateShaderModule"},
		{&f.destroyShaderModule, "vkDestroyShaderModule"},
		{&f.createPipelineCache, "vkCreatePipelineCache"},
		{&f.destroyPipelineCache, "vkDestroyPipelineCache"},
		{&f.getPipelineCacheData, "vkGetPipelineCacheData"},
		{&f.createGraphicsPipelines, "vkCreateGraphicsPipelines"},
		{&f.destroyPipeline, "vkDestroyPipeline"},
		{&f.createPipelineLayout, "vkCreatePipelineLayout"},
		{&f.destroyPipelineLayout, "vkDestroyPipelineLayout"},
		{&f.createSampler, "vkCreateSampler"},
		{&f.destroySampler, "vkDestroySampler"},
		{&f.createDescriptorSetLayout, "vkCreateDescriptorSetLayout"},
		{&f.destroyDescriptorSetLayout, "vkDestroyDescriptorSetLayout"},
		{&f.createDescriptorPool, "vkCreateDescriptorPool"},
		{&f.destroyDescriptorPool, "vkDestroyDescriptorPool"},
		{&f.resetDescriptorPool, "vkResetDescriptorPool"},
		{&f.allocateDescriptorSets, "vkAllocateDescriptorSets"},
		{&f.updateDescriptorSets, "vkUpdateDescriptorSets"},
		{&f.createCommandPool, "vkCreateCommandPool"},
		{&f.destroyCommandPool, "vkDestroyCommandPool"},
		{&f.resetCommandPool, "vkResetCommandPool"},
		{&f.allocateCommandBuffers, "vkAllocateCommandBuffers"},
		{&f.beginCommandBuffer, "vkBeginCommandBuffer"},
		{&f.endCommandBuffer, "vkEndCommandBuffer"},
		{&f.cmdBindPipeline, "vkCmdBindPipeline"},
		{&f.cmdSetViewport, "vkCmdSetViewport"},
		{&f.cmdSetScissor, "vkCmdSetScissor"},
		{&f.cmdBindDescriptorSets, "vkCmdBindDescriptorSets"},
		{&f.cmdDraw, "vkCmdDraw"},
		{&f.cmdCopyBufferToImage, "vkCmdCopyBufferToImage"},
		{&f.cmdCopyImage, "vkCmdCopyImage"},
		{&f.cmdCopyImageToBuffer, "vkCmdCopyImageToBuffer"},
		{&f.cmdClearColorImage, "vkCmdClearColorImage"},
		{&f.cmdClearAttachments, "vkCmdClearAttachments"},
		{&f.cmdPipelineBarrier, "vkCmdPipelineBarrier"},
		{&f.cmdPushConstants, "vkCmdPushConstants"},
		{&f.cmdBeginRendering, rendering[0]},
		{&f.cmdEndRendering, rendering[1]},
	} {
		if *p.fn = proc(p.name); *p.fn == 0 {
			return fmt.Errorf("vulkan: the device has no %s", p.name)
		}
	}
	f.getMemoryFd = proc("vkGetMemoryFdKHR")
	f.getMemoryFdProperties = proc("vkGetMemoryFdPropertiesKHR")
	f.getImageDrmFormatModifierProperties = proc("vkGetImageDrmFormatModifierPropertiesEXT")
	f.createSemaphore = proc("vkCreateSemaphore")
	f.destroySemaphore = proc("vkDestroySemaphore")
	f.getSemaphoreFd = proc("vkGetSemaphoreFdKHR")
	f.importSemaphoreFd = proc("vkImportSemaphoreFdKHR")
	return nil
}

// Vulkan's enumerations used here.
const (
	apiVersion11 = 1<<22 | 1<<12
	apiVersion13 = 1<<22 | 3<<12

	stApplicationInfo                   = 0
	stInstanceCreateInfo                = 1
	stDeviceQueueCreateInfo             = 2
	stDeviceCreateInfo                  = 3
	stSubmitInfo                        = 4
	stMemoryAllocateInfo                = 5
	stMappedMemoryRange                 = 6
	stFenceCreateInfo                   = 8
	stSemaphoreCreateInfo               = 9
	stBufferCreateInfo                  = 12
	stImageCreateInfo                   = 14
	stImageViewCreateInfo               = 15
	stShaderModuleCreateInfo            = 16
	stPipelineCacheCreateInfo           = 17
	stPipelineShaderStageCreateInfo     = 18
	stPipelineVertexInputStateInfo      = 19
	stPipelineInputAssemblyStateInfo    = 20
	stPipelineViewportStateInfo         = 22
	stPipelineRasterizationStateInfo    = 23
	stPipelineMultisampleStateInfo      = 24
	stPipelineColorBlendStateInfo       = 26
	stPipelineDynamicStateInfo          = 27
	stGraphicsPipelineCreateInfo        = 28
	stPipelineLayoutCreateInfo          = 30
	stSamplerCreateInfo                 = 31
	stDescriptorSetLayoutCreateInfo     = 32
	stDescriptorPoolCreateInfo          = 33
	stDescriptorSetAllocateInfo         = 34
	stWriteDescriptorSet                = 35
	stCommandPoolCreateInfo             = 39
	stCommandBufferAllocateInfo         = 40
	stCommandBufferBeginInfo            = 42
	stMemoryBarrier                     = 46
	stImageMemoryBarrier                = 45
	stMemoryDedicatedAllocateInfo       = 1000127001
	stPhysicalDeviceFeatures2           = 1000059000
	stFormatProperties2                 = 1000059002
	stImageFormatProperties2            = 1000059003
	stPhysicalDeviceImageFormatInfo2    = 1000059004
	stPhysicalDeviceExternalImageFormat = 1000071000
	stExternalImageFormatProperties     = 1000071001
	stExternalMemoryImageCreateInfo     = 1000072001
	stExportMemoryAllocateInfo          = 1000072002
	stRenderingInfo                     = 1000044000
	stRenderingAttachmentInfo           = 1000044001
	stPipelineRenderingCreateInfo       = 1000044002
	stDynamicRenderingFeatures          = 1000044003
	stDemoteFeatures                    = 1000276000
	stImportMemoryFdInfo                = 1000074000
	stMemoryFdProperties                = 1000074001
	stMemoryGetFdInfo                   = 1000074002
	stDrmFormatModifierPropertiesList   = 1000158000
	stImageDrmFormatModifierInfo        = 1000158002
	stImageDrmFormatModifierListCreate  = 1000158003
	stImageDrmFormatModifierExplicit    = 1000158004
	stImageDrmFormatModifierProperties  = 1000158005
	stPhysicalDeviceExternalSemaphore   = 1000076000
	stExternalSemaphoreProperties       = 1000076001
	stExportSemaphoreCreateInfo         = 1000077000
	stImportSemaphoreFdInfo             = 1000079000
	stSemaphoreGetFdInfo                = 1000079001

	// externalSemaphoreSyncFd is
	// VK_EXTERNAL_SEMAPHORE_HANDLE_TYPE_SYNC_FD_BIT, and the features
	// VK_EXTERNAL_SEMAPHORE_FEATURE_EXPORTABLE_BIT and IMPORTABLE_BIT.
	externalSemaphoreSyncFd     = 0x10
	externalSemaphoreExportable = 1
	externalSemaphoreImportable = 2
	semaphoreImportTemporary    = 1
	pipelineStageAllCommands    = 0x10000

	physicalDeviceTypeIntegrated = 1
	physicalDeviceTypeDiscrete   = 2
	physicalDeviceTypeVirtual    = 3
	physicalDeviceTypeCPU        = 4

	queueGraphics = 1

	memoryDeviceLocal  = 1
	memoryHostVisible  = 2
	memoryHostCoherent = 4
	memoryHostCached   = 8

	formatR8Unorm           = 9
	formatR8G8Unorm         = 16
	formatR8G8B8A8Unorm     = 37
	formatB8G8R8A8Unorm     = 44
	formatR16G16B16A16Float = 97

	imageType2D          = 1
	imageViewType2D      = 1
	imageTilingOptimal   = 0
	imageTilingLinear    = 1
	imageTilingDrmFormat = 1000158000

	imageUsageTransferSrc = 1
	imageUsageTransferDst = 2
	imageUsageSampled     = 4
	imageUsageColor       = 0x10

	bufferUsageTransferSrc = 1
	bufferUsageTransferDst = 2
	bufferUsageStorage     = 0x20

	formatFeatureSampledImage  = 1
	formatFeatureSampledLinear = 0x1000
	formatFeatureColor         = 0x80
	formatFeatureColorBlend    = 0x100
	formatFeatureTransferSrc   = 0x4000
	formatFeatureTransferDst   = 0x8000

	layoutUndefined     = 0
	layoutGeneral       = 1
	layoutColor         = 2
	layoutShaderRead    = 5
	layoutTransferSrc   = 6
	layoutTransferDst   = 7
	layoutPreinitalized = 8

	aspectColor = 1

	accessShaderRead    = 0x20
	accessColorRead     = 0x80
	accessColorWrite    = 0x100
	accessTransferRead  = 0x800
	accessTransferWrite = 0x1000
	accessHostRead      = 0x2000
	accessMemoryRead    = 0x8000
	accessMemoryWrite   = 0x10000

	stageTop      = 1
	stageVertex   = 8
	stageFragment = 0x80
	stageColor    = 0x400
	stageTransfer = 0x1000
	stageBottom   = 0x2000
	stageHost     = 0x4000
	stageAll      = 0x10000

	shaderStageVertex   = 1
	shaderStageFragment = 0x10

	descriptorCombinedImageSampler = 1
	descriptorUniformBuffer        = 6
	descriptorStorageBuffer        = 7

	filterNearest = 0
	filterLinear  = 1

	samplerAddressClampToEdge = 2

	topologyTriangleStrip = 4

	blendZero              = 0
	blendOne               = 1
	blendOneMinusSrcAlpha  = 7
	blendOneMinusSrc1Color = 16
	blendOneMinusSrc1Alpha = 18

	colorComponentAll = 0xF

	dynamicViewport = 0
	dynamicScissor  = 1

	loadOpLoad     = 0
	loadOpClear    = 1
	loadOpDontCare = 2
	storeOpStore   = 0

	pipelineBindGraphics = 0

	commandPoolTransient = 1
	commandPoolReset     = 2

	commandBufferOneTime = 1

	externalMemoryDmaBuf = 0x200
	externalMemoryOpaque = 1
	// externalMemoryExportable is VK_EXTERNAL_MEMORY_FEATURE_EXPORTABLE_BIT.
	externalMemoryExportable = 2
	// externalMemoryImportable is VK_EXTERNAL_MEMORY_FEATURE_IMPORTABLE_BIT.
	externalMemoryImportable = 4

	sharingExclusive   = 0
	queueFamilyIgnored = ^uint32(0)

	sampleCount1 = 1
)

// vkResult codes the renderer handles.
const (
	vkSuccess         = 0
	vkNotReady        = 1
	vkTimeout         = 2
	vkIncomplete      = 5
	vkErrorOutOfPool  = -1000069000
	vkErrorFragmented = -12
)

type (
	extent3D struct{ w, h, d uint32 }
	offset3D struct{ x, y, z int32 }
	rect2D   struct {
		x, y int32
		w, h uint32
	}
	viewport struct{ x, y, w, h, minDepth, maxDepth float32 }

	applicationInfo struct {
		sType         uint32
		next          unsafe.Pointer
		appName       *byte
		appVersion    uint32
		engineName    *byte
		engineVersion uint32
		apiVersion    uint32
	}
	instanceCreateInfo struct {
		sType      uint32
		next       unsafe.Pointer
		flags      uint32
		app        *applicationInfo
		layerCount uint32
		layers     unsafe.Pointer
		extCount   uint32
		exts       unsafe.Pointer
	}
	deviceQueueCreateInfo struct {
		sType      uint32
		next       unsafe.Pointer
		flags      uint32
		family     uint32
		count      uint32
		priorities *float32
	}
	deviceCreateInfo struct {
		sType      uint32
		next       unsafe.Pointer
		flags      uint32
		queueCount uint32
		queues     *deviceQueueCreateInfo
		layerCount uint32
		layers     unsafe.Pointer
		extCount   uint32
		exts       unsafe.Pointer
		features   unsafe.Pointer
	}
	// physicalDeviceFeatures2's features are VkPhysicalDeviceFeatures'
	// 55 booleans: dualSrcBlend is the eighth.
	physicalDeviceFeatures2 struct {
		sType    uint32
		next     unsafe.Pointer
		features [55]uint32
	}
	dynamicRenderingFeatures struct {
		sType            uint32
		next             unsafe.Pointer
		dynamicRendering uint32
	}
	// demoteFeatures is VkPhysicalDeviceShaderDemoteToHelperInvocationFeatures.
	demoteFeatures struct {
		sType  uint32
		next   unsafe.Pointer
		demote uint32
	}
	// physicalDeviceProperties is VkPhysicalDeviceProperties, read at
	// offsets.
	physicalDeviceProperties [824 / 8]uint64

	queueFamilyProperties struct {
		flags, count, timestampBits uint32
		granularity                 extent3D
	}
	memoryType struct {
		flags, heap uint32
	}
	memoryHeap struct {
		size  uint64
		flags uint32
	}
	physicalDeviceMemoryProperties struct {
		typeCount uint32
		types     [32]memoryType
		heapCount uint32
		heaps     [16]memoryHeap
	}
	extensionProperties struct {
		name    [256]byte
		version uint32
	}
	memoryAllocateInfo struct {
		sType    uint32
		next     unsafe.Pointer
		size     uint64
		typeIndx uint32
	}
	memoryRequirements struct {
		size, alignment uint64
		typeBits        uint32
	}
	mappedMemoryRange struct {
		sType        uint32
		next         unsafe.Pointer
		memory       uintptr
		offset, size uint64
	}
	bufferCreateInfo struct {
		sType       uint32
		next        unsafe.Pointer
		flags       uint32
		size        uint64
		usage       uint32
		sharing     uint32
		familyCount uint32
		families    unsafe.Pointer
	}
	imageCreateInfo struct {
		sType         uint32
		next          unsafe.Pointer
		flags         uint32
		imageType     uint32
		format        uint32
		extent        extent3D
		mipLevels     uint32
		arrayLayers   uint32
		samples       uint32
		tiling        uint32
		usage         uint32
		sharing       uint32
		familyCount   uint32
		families      unsafe.Pointer
		initialLayout uint32
	}
	subresourceRange struct {
		aspect, baseMip, levels, baseLayer, layers uint32
	}
	subresourceLayers struct {
		aspect, mip, baseLayer, layers uint32
	}
	imageViewCreateInfo struct {
		sType      uint32
		next       unsafe.Pointer
		flags      uint32
		image      uintptr
		viewType   uint32
		format     uint32
		components [4]uint32
		subresourceRange
	}
	samplerCreateInfo struct {
		sType                     uint32
		next                      unsafe.Pointer
		flags                     uint32
		magFilter, minFilter      uint32
		mipmapMode                uint32
		addressU, addressV, addrW uint32
		mipLodBias                float32
		anisotropy                uint32
		maxAnisotropy             float32
		compare, compareOp        uint32
		minLod, maxLod            float32
		borderColor               uint32
		unnormalized              uint32
	}
	shaderModuleCreateInfo struct {
		sType    uint32
		next     unsafe.Pointer
		flags    uint32
		codeSize uintptr
		code     unsafe.Pointer
	}
	pipelineCacheCreateInfo struct {
		sType    uint32
		next     unsafe.Pointer
		flags    uint32
		dataSize uintptr
		data     unsafe.Pointer
	}
	descriptorSetLayoutBinding struct {
		binding, descriptorType, count, stages uint32
		immutableSamplers                      unsafe.Pointer
	}
	descriptorSetLayoutCreateInfo struct {
		sType        uint32
		next         unsafe.Pointer
		flags        uint32
		bindingCount uint32
		bindings     unsafe.Pointer
	}
	pushConstantRange struct {
		stages, offset, size uint32
	}
	pipelineLayoutCreateInfo struct {
		sType      uint32
		next       unsafe.Pointer
		flags      uint32
		setCount   uint32
		sets       unsafe.Pointer
		rangeCount uint32
		ranges     unsafe.Pointer
	}
	descriptorPoolSize struct {
		descriptorType, count uint32
	}
	descriptorPoolCreateInfo struct {
		sType     uint32
		next      unsafe.Pointer
		flags     uint32
		maxSets   uint32
		sizeCount uint32
		sizes     unsafe.Pointer
	}
	descriptorSetAllocateInfo struct {
		sType   uint32
		next    unsafe.Pointer
		pool    uintptr
		count   uint32
		layouts unsafe.Pointer
	}
	descriptorImageInfo struct {
		sampler, view uintptr
		layout        uint32
	}
	descriptorBufferInfo struct {
		buffer        uintptr
		offset, rangE uint64
	}
	writeDescriptorSet struct {
		sType          uint32
		next           unsafe.Pointer
		set            uintptr
		binding        uint32
		arrayElement   uint32
		count          uint32
		descriptorType uint32
		image          unsafe.Pointer
		buffer         unsafe.Pointer
		texelView      unsafe.Pointer
	}
	specializationMapEntry struct {
		id, offset uint32
		size       uintptr
	}
	specializationInfo struct {
		entryCount uint32
		entries    unsafe.Pointer
		dataSize   uintptr
		data       unsafe.Pointer
	}
	pipelineShaderStageCreateInfo struct {
		sType  uint32
		next   unsafe.Pointer
		flags  uint32
		stage  uint32
		module uintptr
		name   *byte
		spec   unsafe.Pointer
	}
	pipelineVertexInputStateCreateInfo struct {
		sType          uint32
		next           unsafe.Pointer
		flags          uint32
		bindingCount   uint32
		bindings       unsafe.Pointer
		attributeCount uint32
		attributes     unsafe.Pointer
	}
	pipelineInputAssemblyStateCreateInfo struct {
		sType            uint32
		next             unsafe.Pointer
		flags            uint32
		topology         uint32
		primitiveRestart uint32
	}
	pipelineViewportStateCreateInfo struct {
		sType         uint32
		next          unsafe.Pointer
		flags         uint32
		viewportCount uint32
		viewports     unsafe.Pointer
		scissorCount  uint32
		scissors      unsafe.Pointer
	}
	pipelineRasterizationStateCreateInfo struct {
		sType                                    uint32
		next                                     unsafe.Pointer
		flags                                    uint32
		depthClamp, rasterizerDiscard            uint32
		polygonMode, cullMode, frontFace         uint32
		depthBias                                uint32
		depthBiasConstant, depthBiasClamp, slope float32
		lineWidth                                float32
	}
	pipelineMultisampleStateCreateInfo struct {
		sType                       uint32
		next                        unsafe.Pointer
		flags                       uint32
		samples                     uint32
		sampleShading               uint32
		minSampleShading            float32
		sampleMask                  unsafe.Pointer
		alphaToCoverage, alphaToOne uint32
	}
	pipelineColorBlendAttachmentState struct {
		enable                                 uint32
		srcColor, dstColor, colorOp            uint32
		srcAlpha, dstAlpha, alphaOp, writeMask uint32
	}
	pipelineColorBlendStateCreateInfo struct {
		sType           uint32
		next            unsafe.Pointer
		flags           uint32
		logicOpEnable   uint32
		logicOp         uint32
		attachmentCount uint32
		attachments     unsafe.Pointer
		constants       [4]float32
	}
	pipelineDynamicStateCreateInfo struct {
		sType  uint32
		next   unsafe.Pointer
		flags  uint32
		count  uint32
		states unsafe.Pointer
	}
	pipelineRenderingCreateInfo struct {
		sType         uint32
		next          unsafe.Pointer
		viewMask      uint32
		colorCount    uint32
		colorFormats  unsafe.Pointer
		depthFormat   uint32
		stencilFormat uint32
	}
	graphicsPipelineCreateInfo struct {
		sType          uint32
		next           unsafe.Pointer
		flags          uint32
		stageCount     uint32
		stages         unsafe.Pointer
		vertexInput    unsafe.Pointer
		inputAssembly  unsafe.Pointer
		tessellation   unsafe.Pointer
		viewport       unsafe.Pointer
		rasterization  unsafe.Pointer
		multisample    unsafe.Pointer
		depthStencil   unsafe.Pointer
		colorBlend     unsafe.Pointer
		dynamic        unsafe.Pointer
		layout         uintptr
		renderPass     uintptr
		subpass        uint32
		basePipeline   uintptr
		basePipelineIx int32
	}
	commandPoolCreateInfo struct {
		sType  uint32
		next   unsafe.Pointer
		flags  uint32
		family uint32
	}
	commandBufferAllocateInfo struct {
		sType uint32
		next  unsafe.Pointer
		pool  uintptr
		level uint32
		count uint32
	}
	commandBufferBeginInfo struct {
		sType       uint32
		next        unsafe.Pointer
		flags       uint32
		inheritance unsafe.Pointer
	}
	submitInfo struct {
		sType            uint32
		next             unsafe.Pointer
		waitCount        uint32
		waitSemaphores   unsafe.Pointer
		waitStages       unsafe.Pointer
		cbCount          uint32
		cbs              unsafe.Pointer
		signalCount      uint32
		signalSemaphores unsafe.Pointer
	}
	semaphoreCreateInfo struct {
		sType uint32
		next  unsafe.Pointer
		flags uint32
	}
	exportSemaphoreCreateInfo struct {
		sType       uint32
		next        unsafe.Pointer
		handleTypes uint32
	}
	semaphoreGetFdInfo struct {
		sType      uint32
		next       unsafe.Pointer
		semaphore  uintptr
		handleType uint32
	}
	importSemaphoreFdInfo struct {
		sType      uint32
		next       unsafe.Pointer
		semaphore  uintptr
		flags      uint32
		handleType uint32
		fd         int32
	}
	physicalDeviceExternalSemaphoreInfo struct {
		sType      uint32
		next       unsafe.Pointer
		handleType uint32
	}
	externalSemaphoreProperties struct {
		sType                         uint32
		next                          unsafe.Pointer
		exportFromImportedHandleTypes uint32
		compatibleHandleTypes         uint32
		features                      uint32
	}
	fenceCreateInfo struct {
		sType uint32
		next  unsafe.Pointer
		flags uint32
	}
	memoryBarrier struct {
		sType    uint32
		next     unsafe.Pointer
		src, dst uint32
	}
	imageMemoryBarrier struct {
		sType                uint32
		next                 unsafe.Pointer
		src, dst             uint32
		oldLayout, newLayout uint32
		srcFamily, dstFamily uint32
		image                uintptr
		subresourceRange
	}
	bufferImageCopy struct {
		offset      uint64
		rowLength   uint32
		imageHeight uint32
		subresourceLayers
		imageOffset offset3D
		imageExtent extent3D
	}
	imageCopy struct {
		src       subresourceLayers
		srcOffset offset3D
		dst       subresourceLayers
		dstOffset offset3D
		extent    extent3D
	}
	clearAttachment struct {
		aspect     uint32
		attachment uint32
		color      [4]float32
	}
	clearRect struct {
		rect              rect2D
		baseLayer, layers uint32
	}
	renderingAttachmentInfo struct {
		sType           uint32
		next            unsafe.Pointer
		view            uintptr
		layout          uint32
		resolveMode     uint32
		resolveView     uintptr
		resolveLayout   uint32
		loadOp, storeOp uint32
		clear           [4]float32
	}
	renderingInfo struct {
		sType      uint32
		next       unsafe.Pointer
		flags      uint32
		area       rect2D
		layerCount uint32
		viewMask   uint32
		colorCount uint32
		colors     unsafe.Pointer
		depth      unsafe.Pointer
		stencil    unsafe.Pointer
	}

	// DMA-BUFs.
	externalMemoryImageCreateInfo struct {
		sType       uint32
		next        unsafe.Pointer
		handleTypes uint32
	}
	exportMemoryAllocateInfo struct {
		sType       uint32
		next        unsafe.Pointer
		handleTypes uint32
	}
	memoryDedicatedAllocateInfo struct {
		sType  uint32
		next   unsafe.Pointer
		image  uintptr
		buffer uintptr
	}
	memoryGetFdInfo struct {
		sType      uint32
		next       unsafe.Pointer
		memory     uintptr
		handleType uint32
	}
	memoryFdProperties struct {
		sType    uint32
		next     unsafe.Pointer
		typeBits uint32
	}
	importMemoryFdInfo struct {
		sType      uint32
		next       unsafe.Pointer
		handleType uint32
		fd         int32
	}
	imageDrmFormatModifierListCreateInfo struct {
		sType     uint32
		next      unsafe.Pointer
		count     uint32
		modifiers unsafe.Pointer
	}
	imageDrmFormatModifierExplicitCreateInfo struct {
		sType      uint32
		next       unsafe.Pointer
		modifier   uint64
		planeCount uint32
		layouts    unsafe.Pointer
	}
	subresourceLayout struct {
		offset, size, rowPitch, arrayPitch, depthPitch uint64
	}
	imageSubresource struct {
		aspect, mip, layer uint32
	}
	imageDrmFormatModifierProperties struct {
		sType    uint32
		next     unsafe.Pointer
		modifier uint64
	}
	drmFormatModifierPropertiesList struct {
		sType      uint32
		next       unsafe.Pointer
		count      uint32
		properties unsafe.Pointer
	}
	drmFormatModifierProperties struct {
		modifier   uint64
		planeCount uint32
		features   uint32
	}
	formatProperties struct {
		linear, optimal, buffer uint32
	}
	formatProperties2 struct {
		sType uint32
		next  unsafe.Pointer
		formatProperties
	}
	physicalDeviceImageFormatInfo2 struct {
		sType                          uint32
		next                           unsafe.Pointer
		format, imageType, tiling, use uint32
		flags                          uint32
	}
	physicalDeviceImageDrmFormatModifierInfo struct {
		sType       uint32
		next        unsafe.Pointer
		modifier    uint64
		sharing     uint32
		familyCount uint32
		families    unsafe.Pointer
	}
	physicalDeviceExternalImageFormatInfo struct {
		sType      uint32
		next       unsafe.Pointer
		handleType uint32
	}
	imageFormatProperties2 struct {
		sType           uint32
		next            unsafe.Pointer
		maxExtent       extent3D
		maxMipLevels    uint32
		maxArrayLayers  uint32
		sampleCounts    uint32
		maxResourceSize uint64
	}
	externalImageFormatProperties struct {
		sType                                uint32
		next                                 unsafe.Pointer
		features, exportFrom, compatibleWith uint32
	}
)

// Offsets in VkPhysicalDeviceProperties.
const (
	propsAPIVersion          = 0
	propsDeviceType          = 16
	propsDeviceName          = 20
	propsPipelineCacheUUID   = 276
	propsLimits              = 296
	limitMaxImageDimension2D = propsLimits + 4
	limitMaxPushConstants    = propsLimits + 32
	limitMinUniformAlign     = propsLimits + 320
	limitMinStorageAlign     = propsLimits + 328
	limitNonCoherentAtomSize = propsLimits + 496
)

func (p *physicalDeviceProperties) u32(off int) uint32 {
	return *(*uint32)(unsafe.Add(unsafe.Pointer(p), off))
}

func (p *physicalDeviceProperties) u64(off int) uint64 {
	return *(*uint64)(unsafe.Add(unsafe.Pointer(p), off))
}

func (p *physicalDeviceProperties) bytes(off, n int) []byte {
	return unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(p), off)), n)
}
