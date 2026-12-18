//go:build linux && !android && (amd64 || arm64 || loong64)

// Package vktest draws a triangle with a vertex and a fragment shader of
// SPIR-V with Vulkan, through purego, and reads its pixels back: what the
// tests of package spirv run their modules with on the GPU. It is a
// harness of tests, not a renderer: it makes everything anew for each
// draw.
package vktest

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Image is an image a shader reads: its pixels, RGBA, as floats.
type Image struct {
	W, H int
	Pix  []float32
}

// Draw is what Render draws: a triangle of three vertices, which the
// vertex shader places (by gl_VertexIndex), over a target of Width by
// Height pixels of RGBA floats, cleared to zero.
type Draw struct {
	Vertex, Fragment []uint32
	Width, Height    int
	// Push are the push constants of both stages.
	Push []byte
	// Uniforms are the uniform buffer at set 1, binding 0.
	Uniforms []byte
	// Images are the sampler2Ds at set 1, bindings 1 to 4; set 0 has a
	// sampler2D at binding 1. Transparent where nil.
	Images [4]*Image
}

const (
	sTypeApplicationInfo           = 0
	sTypeInstanceCreateInfo        = 1
	sTypeDeviceQueueCreateInfo     = 2
	sTypeDeviceCreateInfo          = 3
	sTypeSubmitInfo                = 4
	sTypeMemoryAllocateInfo        = 5
	sTypeBufferCreateInfo          = 12
	sTypeImageCreateInfo           = 14
	sTypeImageViewCreateInfo       = 15
	sTypeShaderModuleCreateInfo    = 16
	sTypePipelineShaderStage       = 18
	sTypePipelineVertexInput       = 19
	sTypePipelineInputAssembly     = 20
	sTypePipelineViewport          = 22
	sTypePipelineRasterization     = 23
	sTypePipelineMultisample       = 24
	sTypePipelineColorBlend        = 26
	sTypeGraphicsPipeline          = 28
	sTypePipelineLayout            = 30
	sTypeSamplerCreateInfo         = 31
	sTypeDescriptorSetLayout       = 32
	sTypeDescriptorPool            = 33
	sTypeDescriptorSetAllocateInfo = 34
	sTypeWriteDescriptorSet        = 35
	sTypeFramebuffer               = 37
	sTypeRenderPass                = 38
	sTypeCommandPool               = 39
	sTypeCommandBufferAllocate     = 40
	sTypeCommandBufferBegin        = 42
	sTypeRenderPassBegin           = 43
	sTypeImageMemoryBarrier        = 45
	sTypeDemoteFeatures            = 1000276000
	sTypeMemoryBarrier             = 46

	formatRGBA32F = 109

	imageUsageTransferSrc = 0x1
	imageUsageTransferDst = 0x2
	imageUsageSampled     = 0x4
	imageUsageColor       = 0x10

	bufferUsageTransferSrc = 0x1
	bufferUsageTransferDst = 0x2
	bufferUsageUniform     = 0x10

	memDeviceLocal  = 0x1
	memHostVisible  = 0x2
	memHostCoherent = 0x4

	layoutUndefined   = 0
	layoutColor       = 2
	layoutShaderRead  = 5
	layoutTransferSrc = 6
	layoutTransferDst = 7

	descSampler = 1
	descUniform = 6

	stageVertex   = 0x1
	stageFragment = 0x10

	pipeTopOfPipe   = 0x1
	pipeFragment    = 0x80
	pipeColorOutput = 0x400
	pipeTransfer    = 0x1000
	pipeHost        = 0x4000

	accessShaderRead  = 0x20
	accessColorWrite  = 0x100
	accessTransferRd  = 0x800
	accessTransferWr  = 0x1000
	accessHostRead    = 0x2000
	queueFamilyIgnore = ^uint32(0)

	deviceTypeCPU = 4
)

type (
	applicationInfo struct {
		sType                     uint32
		pNext                     unsafe.Pointer
		appName                   *byte
		appVersion                uint32
		engineName                *byte
		engineVersion, apiVersion uint32
	}
	instanceCreateInfo struct {
		sType          uint32
		pNext          unsafe.Pointer
		flags          uint32
		appInfo        *applicationInfo
		layerCount     uint32
		layers         unsafe.Pointer
		extensionCount uint32
		extensions     unsafe.Pointer
	}
	deviceQueueCreateInfo struct {
		sType                uint32
		pNext                unsafe.Pointer
		flags, family, count uint32
		priorities           *float32
	}
	demoteFeatures struct {
		sType  uint32
		pNext  unsafe.Pointer
		demote uint32
	}
	deviceCreateInfo struct {
		sType          uint32
		pNext          unsafe.Pointer
		flags          uint32
		queueCount     uint32
		queues         *deviceQueueCreateInfo
		layerCount     uint32
		layers         unsafe.Pointer
		extensionCount uint32
		extensions     unsafe.Pointer
		features       unsafe.Pointer
	}
	commandPoolCreateInfo struct {
		sType         uint32
		pNext         unsafe.Pointer
		flags, family uint32
	}
	commandBufferAllocateInfo struct {
		sType        uint32
		pNext        unsafe.Pointer
		pool         uintptr
		level, count uint32
	}
	commandBufferBeginInfo struct {
		sType       uint32
		pNext       unsafe.Pointer
		flags       uint32
		inheritance unsafe.Pointer
	}
	submitInfo struct {
		sType            uint32
		pNext            unsafe.Pointer
		waitCount        uint32
		wait, waitStages unsafe.Pointer
		commandCount     uint32
		commands         *uintptr
		signalCount      uint32
		signal           unsafe.Pointer
	}
	bufferCreateInfo struct {
		sType       uint32
		pNext       unsafe.Pointer
		flags       uint32
		size        uint64
		usage       uint32
		sharing     uint32
		familyCount uint32
		families    unsafe.Pointer
	}
	memoryRequirements struct {
		size, alignment uint64
		typeBits        uint32
	}
	memoryAllocateInfo struct {
		sType    uint32
		pNext    unsafe.Pointer
		size     uint64
		typeIndx uint32
	}
	extent3D         struct{ w, h, d uint32 }
	subresourceRange struct {
		aspect, baseMip, levels, baseLayer, layers uint32
	}
	imageCreateInfo struct {
		sType                    uint32
		pNext                    unsafe.Pointer
		flags, imageType, format uint32
		extent                   extent3D
		mips, layers, samples    uint32
		tiling, usage, sharing   uint32
		familyCount              uint32
		families                 unsafe.Pointer
		initialLayout            uint32
	}
	imageViewCreateInfo struct {
		sType            uint32
		pNext            unsafe.Pointer
		flags            uint32
		image            uintptr
		viewType, format uint32
		components       [4]uint32
		subresource      subresourceRange
	}
	samplerCreateInfo struct {
		sType                   uint32
		pNext                   unsafe.Pointer
		flags, mag, min, mipmap uint32
		addrU, addrV, addrW     uint32
		lodBias                 float32
		anisotropy              uint32
		maxAnisotropy           float32
		compare, compareOp      uint32
		minLod, maxLod          float32
		border, unnormalized    uint32
	}
	shaderModuleCreateInfo struct {
		sType uint32
		pNext unsafe.Pointer
		flags uint32
		size  uintptr
		code  *uint32
	}
	descriptorSetLayoutBinding struct {
		binding, descType, count, stages uint32
		immutable                        unsafe.Pointer
	}
	descriptorSetLayoutCreateInfo struct {
		sType    uint32
		pNext    unsafe.Pointer
		flags    uint32
		count    uint32
		bindings *descriptorSetLayoutBinding
	}
	pushConstantRange        struct{ stages, offset, size uint32 }
	pipelineLayoutCreateInfo struct {
		sType      uint32
		pNext      unsafe.Pointer
		flags      uint32
		setCount   uint32
		sets       *uintptr
		pushCount  uint32
		pushRanges *pushConstantRange
	}
	attachmentDescription struct {
		flags, format, samples, load, store, stencilLoad, stencilStore, initial, final uint32
	}
	attachmentReference struct{ attachment, layout uint32 }
	subpassDescription  struct {
		flags, bindPoint uint32
		inputCount       uint32
		inputs           unsafe.Pointer
		colorCount       uint32
		colors           *attachmentReference
		resolves         unsafe.Pointer
		depth            unsafe.Pointer
		preserveCount    uint32
		preserves        unsafe.Pointer
	}
	renderPassCreateInfo struct {
		sType           uint32
		pNext           unsafe.Pointer
		flags           uint32
		attachmentCount uint32
		attachments     *attachmentDescription
		subpassCount    uint32
		subpasses       *subpassDescription
		dependencyCount uint32
		dependencies    unsafe.Pointer
	}
	framebufferCreateInfo struct {
		sType                uint32
		pNext                unsafe.Pointer
		flags                uint32
		renderPass           uintptr
		attachmentCount      uint32
		attachments          *uintptr
		width, height, layer uint32
	}
	shaderStageCreateInfo struct {
		sType          uint32
		pNext          unsafe.Pointer
		flags, stage   uint32
		module         uintptr
		name           *byte
		specialization unsafe.Pointer
	}
	vertexInputStateCreateInfo struct {
		sType               uint32
		pNext               unsafe.Pointer
		flags, bindingCount uint32
		bindings            unsafe.Pointer
		attributeCount      uint32
		attributes          unsafe.Pointer
	}
	inputAssemblyStateCreateInfo struct {
		sType                    uint32
		pNext                    unsafe.Pointer
		flags, topology, restart uint32
	}
	viewport struct{ x, y, w, h, minDepth, maxDepth float32 }
	rect2D   struct {
		x, y int32
		w, h uint32
	}
	viewportStateCreateInfo struct {
		sType                uint32
		pNext                unsafe.Pointer
		flags, viewportCount uint32
		viewports            *viewport
		scissorCount         uint32
		scissors             *rect2D
	}
	rasterizationStateCreateInfo struct {
		sType                                                       uint32
		pNext                                                       unsafe.Pointer
		flags, depthClamp, discard, polygon, cull, front, depthBias uint32
		biasConstant, biasClamp, biasSlope, lineWidth               float32
	}
	multisampleStateCreateInfo struct {
		sType                   uint32
		pNext                   unsafe.Pointer
		flags, samples, shading uint32
		minShading              float32
		mask                    unsafe.Pointer
		alphaToCoverage, toOne  uint32
	}
	colorBlendAttachmentState struct {
		blend, srcColor, dstColor, colorOp, srcAlpha, dstAlpha, alphaOp, writeMask uint32
	}
	colorBlendStateCreateInfo struct {
		sType                    uint32
		pNext                    unsafe.Pointer
		flags, logicOpEnable, op uint32
		count                    uint32
		attachments              *colorBlendAttachmentState
		constants                [4]float32
	}
	graphicsPipelineCreateInfo struct {
		sType              uint32
		pNext              unsafe.Pointer
		flags, stageCount  uint32
		stages             *shaderStageCreateInfo
		vertexInput        *vertexInputStateCreateInfo
		inputAssembly      *inputAssemblyStateCreateInfo
		tessellation       unsafe.Pointer
		viewport           *viewportStateCreateInfo
		rasterization      *rasterizationStateCreateInfo
		multisample        *multisampleStateCreateInfo
		depthStencil       unsafe.Pointer
		colorBlend         *colorBlendStateCreateInfo
		dynamic            unsafe.Pointer
		layout, renderPass uintptr
		subpass            uint32
		base               uintptr
		baseIndex          int32
	}
	descriptorPoolSize       struct{ descType, count uint32 }
	descriptorPoolCreateInfo struct {
		sType                 uint32
		pNext                 unsafe.Pointer
		flags, maxSets, count uint32
		sizes                 *descriptorPoolSize
	}
	descriptorSetAllocateInfo struct {
		sType   uint32
		pNext   unsafe.Pointer
		pool    uintptr
		count   uint32
		layouts *uintptr
	}
	descriptorImageInfo struct {
		sampler, view uintptr
		layout        uint32
	}
	descriptorBufferInfo struct {
		buffer      uintptr
		offset, rng uint64
	}
	writeDescriptorSet struct {
		sType                   uint32
		pNext                   unsafe.Pointer
		set                     uintptr
		binding, element, count uint32
		descType                uint32
		images                  *descriptorImageInfo
		buffers                 *descriptorBufferInfo
		texelViews              unsafe.Pointer
	}
	imageMemoryBarrier struct {
		sType                uint32
		pNext                unsafe.Pointer
		srcAccess, dstAccess uint32
		oldLayout, newLayout uint32
		srcFamily, dstFamily uint32
		image                uintptr
		subresource          subresourceRange
	}
	memoryBarrier struct {
		sType                uint32
		pNext                unsafe.Pointer
		srcAccess, dstAccess uint32
	}
	bufferImageCopy struct {
		offset                         uint64
		rowLength, imageHeight         uint32
		aspect, mip, baseLayer, layers uint32
		x, y, z                        int32
		extent                         extent3D
	}
	renderPassBeginInfo struct {
		sType          uint32
		pNext          unsafe.Pointer
		renderPass, fb uintptr
		area           rect2D
		clearCount     uint32
		clears         *[4]float32
	}
)

// The functions of Vulkan 1.0 the harness calls, which the loader
// exports.
var vk struct {
	createInstance              func(*instanceCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyInstance             func(uintptr, unsafe.Pointer)
	enumeratePhysicalDevices    func(uintptr, *uint32, *uintptr) int32
	getPhysicalDeviceProperties func(uintptr, unsafe.Pointer)
	getQueueFamilyProperties    func(uintptr, *uint32, unsafe.Pointer)
	getMemoryProperties         func(uintptr, unsafe.Pointer)
	createDevice                func(uintptr, *deviceCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyDevice               func(uintptr, unsafe.Pointer)
	getDeviceQueue              func(uintptr, uint32, uint32, *uintptr)
	enumerateDeviceExtensions   func(uintptr, *byte, *uint32, unsafe.Pointer) int32
	createCommandPool           func(uintptr, *commandPoolCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyCommandPool          func(uintptr, uintptr, unsafe.Pointer)
	allocateCommandBuffers      func(uintptr, *commandBufferAllocateInfo, *uintptr) int32
	beginCommandBuffer          func(uintptr, *commandBufferBeginInfo) int32
	endCommandBuffer            func(uintptr) int32
	queueSubmit                 func(uintptr, uint32, *submitInfo, uintptr) int32
	queueWaitIdle               func(uintptr) int32
	createBuffer                func(uintptr, *bufferCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyBuffer               func(uintptr, uintptr, unsafe.Pointer)
	getBufferMemoryRequirements func(uintptr, uintptr, *memoryRequirements)
	allocateMemory              func(uintptr, *memoryAllocateInfo, unsafe.Pointer, *uintptr) int32
	freeMemory                  func(uintptr, uintptr, unsafe.Pointer)
	bindBufferMemory            func(uintptr, uintptr, uintptr, uint64) int32
	mapMemory                   func(uintptr, uintptr, uint64, uint64, uint32, *unsafe.Pointer) int32
	unmapMemory                 func(uintptr, uintptr)
	createImage                 func(uintptr, *imageCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyImage                func(uintptr, uintptr, unsafe.Pointer)
	getImageMemoryRequirements  func(uintptr, uintptr, *memoryRequirements)
	bindImageMemory             func(uintptr, uintptr, uintptr, uint64) int32
	createImageView             func(uintptr, *imageViewCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyImageView            func(uintptr, uintptr, unsafe.Pointer)
	createSampler               func(uintptr, *samplerCreateInfo, unsafe.Pointer, *uintptr) int32
	destroySampler              func(uintptr, uintptr, unsafe.Pointer)
	createShaderModule          func(uintptr, *shaderModuleCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyShaderModule         func(uintptr, uintptr, unsafe.Pointer)
	createDescriptorSetLayout   func(uintptr, *descriptorSetLayoutCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyDescriptorSetLayout  func(uintptr, uintptr, unsafe.Pointer)
	createPipelineLayout        func(uintptr, *pipelineLayoutCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyPipelineLayout       func(uintptr, uintptr, unsafe.Pointer)
	createRenderPass            func(uintptr, *renderPassCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyRenderPass           func(uintptr, uintptr, unsafe.Pointer)
	createFramebuffer           func(uintptr, *framebufferCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyFramebuffer          func(uintptr, uintptr, unsafe.Pointer)
	createGraphicsPipelines     func(uintptr, uintptr, uint32, *graphicsPipelineCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyPipeline             func(uintptr, uintptr, unsafe.Pointer)
	createDescriptorPool        func(uintptr, *descriptorPoolCreateInfo, unsafe.Pointer, *uintptr) int32
	destroyDescriptorPool       func(uintptr, uintptr, unsafe.Pointer)
	allocateDescriptorSets      func(uintptr, *descriptorSetAllocateInfo, *uintptr) int32
	updateDescriptorSets        func(uintptr, uint32, *writeDescriptorSet, uint32, unsafe.Pointer)
	cmdPipelineBarrier          func(uintptr, uint32, uint32, uint32, uint32, unsafe.Pointer, uint32, unsafe.Pointer, uint32, *imageMemoryBarrier)
	cmdCopyBufferToImage        func(uintptr, uintptr, uintptr, uint32, uint32, *bufferImageCopy)
	cmdCopyImageToBuffer        func(uintptr, uintptr, uint32, uintptr, uint32, *bufferImageCopy)
	cmdBeginRenderPass          func(uintptr, *renderPassBeginInfo, uint32)
	cmdEndRenderPass            func(uintptr)
	cmdBindPipeline             func(uintptr, uint32, uintptr)
	cmdBindDescriptorSets       func(uintptr, uint32, uintptr, uint32, uint32, *uintptr, uint32, unsafe.Pointer)
	cmdPushConstants            func(uintptr, uintptr, uint32, uint32, uint32, unsafe.Pointer)
	cmdDraw                     func(uintptr, uint32, uint32, uint32, uint32)
}

var (
	loadOnce sync.Once
	loadErr  error
)

func load() error {
	loadOnce.Do(func() {
		lib, err := purego.Dlopen("libvulkan.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			loadErr = err
			return
		}
		defer func() {
			if r := recover(); r != nil {
				loadErr = fmt.Errorf("vktest: %v", r)
			}
		}()
		for name, f := range map[string]any{
			"vkCreateInstance":                         &vk.createInstance,
			"vkDestroyInstance":                        &vk.destroyInstance,
			"vkEnumeratePhysicalDevices":               &vk.enumeratePhysicalDevices,
			"vkGetPhysicalDeviceProperties":            &vk.getPhysicalDeviceProperties,
			"vkGetPhysicalDeviceQueueFamilyProperties": &vk.getQueueFamilyProperties,
			"vkGetPhysicalDeviceMemoryProperties":      &vk.getMemoryProperties,
			"vkCreateDevice":                           &vk.createDevice,
			"vkDestroyDevice":                          &vk.destroyDevice,
			"vkGetDeviceQueue":                         &vk.getDeviceQueue,
			"vkEnumerateDeviceExtensionProperties":     &vk.enumerateDeviceExtensions,
			"vkCreateCommandPool":                      &vk.createCommandPool,
			"vkDestroyCommandPool":                     &vk.destroyCommandPool,
			"vkAllocateCommandBuffers":                 &vk.allocateCommandBuffers,
			"vkBeginCommandBuffer":                     &vk.beginCommandBuffer,
			"vkEndCommandBuffer":                       &vk.endCommandBuffer,
			"vkQueueSubmit":                            &vk.queueSubmit,
			"vkQueueWaitIdle":                          &vk.queueWaitIdle,
			"vkCreateBuffer":                           &vk.createBuffer,
			"vkDestroyBuffer":                          &vk.destroyBuffer,
			"vkGetBufferMemoryRequirements":            &vk.getBufferMemoryRequirements,
			"vkAllocateMemory":                         &vk.allocateMemory,
			"vkFreeMemory":                             &vk.freeMemory,
			"vkBindBufferMemory":                       &vk.bindBufferMemory,
			"vkMapMemory":                              &vk.mapMemory,
			"vkUnmapMemory":                            &vk.unmapMemory,
			"vkCreateImage":                            &vk.createImage,
			"vkDestroyImage":                           &vk.destroyImage,
			"vkGetImageMemoryRequirements":             &vk.getImageMemoryRequirements,
			"vkBindImageMemory":                        &vk.bindImageMemory,
			"vkCreateImageView":                        &vk.createImageView,
			"vkDestroyImageView":                       &vk.destroyImageView,
			"vkCreateSampler":                          &vk.createSampler,
			"vkDestroySampler":                         &vk.destroySampler,
			"vkCreateShaderModule":                     &vk.createShaderModule,
			"vkDestroyShaderModule":                    &vk.destroyShaderModule,
			"vkCreateDescriptorSetLayout":              &vk.createDescriptorSetLayout,
			"vkDestroyDescriptorSetLayout":             &vk.destroyDescriptorSetLayout,
			"vkCreatePipelineLayout":                   &vk.createPipelineLayout,
			"vkDestroyPipelineLayout":                  &vk.destroyPipelineLayout,
			"vkCreateRenderPass":                       &vk.createRenderPass,
			"vkDestroyRenderPass":                      &vk.destroyRenderPass,
			"vkCreateFramebuffer":                      &vk.createFramebuffer,
			"vkDestroyFramebuffer":                     &vk.destroyFramebuffer,
			"vkCreateGraphicsPipelines":                &vk.createGraphicsPipelines,
			"vkDestroyPipeline":                        &vk.destroyPipeline,
			"vkCreateDescriptorPool":                   &vk.createDescriptorPool,
			"vkDestroyDescriptorPool":                  &vk.destroyDescriptorPool,
			"vkAllocateDescriptorSets":                 &vk.allocateDescriptorSets,
			"vkUpdateDescriptorSets":                   &vk.updateDescriptorSets,
			"vkCmdPipelineBarrier":                     &vk.cmdPipelineBarrier,
			"vkCmdCopyBufferToImage":                   &vk.cmdCopyBufferToImage,
			"vkCmdCopyImageToBuffer":                   &vk.cmdCopyImageToBuffer,
			"vkCmdBeginRenderPass":                     &vk.cmdBeginRenderPass,
			"vkCmdEndRenderPass":                       &vk.cmdEndRenderPass,
			"vkCmdBindPipeline":                        &vk.cmdBindPipeline,
			"vkCmdBindDescriptorSets":                  &vk.cmdBindDescriptorSets,
			"vkCmdPushConstants":                       &vk.cmdPushConstants,
			"vkCmdDraw":                                &vk.cmdDraw,
		} {
			purego.RegisterLibFunc(f, lib, name)
		}
	})
	return loadErr
}

func check(r int32, what string) error {
	if r != 0 {
		return fmt.Errorf("vktest: %s: VkResult %d", what, r)
	}
	return nil
}

// Device is a Vulkan device and a queue of it.
type Device struct {
	instance, physical, device, queue uintptr
	family                            uint32
	name                              string
	cpu, demote                       bool
	memTypes                          []uint32 // the property flags of each memory type
	mu                                sync.Mutex
}

// Open opens the first device that draws, preferring a GPU to a CPU's
// (lavapipe).
func Open() (*Device, error) {
	if err := load(); err != nil {
		return nil, err
	}
	app := &applicationInfo{sType: sTypeApplicationInfo, apiVersion: 1<<22 | 1<<12}
	ici := &instanceCreateInfo{sType: sTypeInstanceCreateInfo, appInfo: app}
	d := &Device{}
	if err := check(vk.createInstance(ici, nil, &d.instance), "vkCreateInstance"); err != nil {
		return nil, err
	}
	var n uint32
	vk.enumeratePhysicalDevices(d.instance, &n, nil)
	if n == 0 {
		d.Close()
		return nil, errors.New("vktest: no Vulkan device")
	}
	devs := make([]uintptr, n)
	vk.enumeratePhysicalDevices(d.instance, &n, &devs[0])
	best := -1
	for i, pd := range devs[:n] {
		props := make([]byte, 1024)
		vk.getPhysicalDeviceProperties(pd, unsafe.Pointer(&props[0]))
		cpu := *(*uint32)(unsafe.Pointer(&props[16])) == deviceTypeCPU
		if family, ok := graphicsFamily(pd); ok && (best < 0 || d.cpu && !cpu) {
			best, d.physical, d.family, d.cpu = i, pd, family, cpu
			name := props[20 : 20+256]
			for k, c := range name {
				if c == 0 {
					name = name[:k]
					break
				}
			}
			d.name = string(name)
		}
	}
	if best < 0 {
		d.Close()
		return nil, errors.New("vktest: no Vulkan device draws")
	}
	mem := make([]byte, 520)
	vk.getMemoryProperties(d.physical, unsafe.Pointer(&mem[0]))
	count := *(*uint32)(unsafe.Pointer(&mem[0]))
	for i := range count {
		d.memTypes = append(d.memTypes, *(*uint32)(unsafe.Pointer(&mem[4+8*i])))
	}
	prio := float32(1)
	qci := &deviceQueueCreateInfo{sType: sTypeDeviceQueueCreateInfo, family: d.family, count: 1, priorities: &prio}
	dci := &deviceCreateInfo{sType: sTypeDeviceCreateInfo, queueCount: 1, queues: qci}
	// Demotion to helper invocations, where the device has it.
	demoteExt := append([]byte("VK_EXT_shader_demote_to_helper_invocation"), 0)
	exts := []*byte{&demoteExt[0]}
	feature := &demoteFeatures{sType: sTypeDemoteFeatures, demote: 1}
	if hasExtension(d.physical, string(demoteExt[:len(demoteExt)-1])) {
		dci.extensionCount, dci.extensions, dci.pNext = 1, unsafe.Pointer(&exts[0]), unsafe.Pointer(feature)
		d.demote = true
	}
	if err := check(vk.createDevice(d.physical, dci, nil, &d.device), "vkCreateDevice"); err != nil {
		d.Close()
		return nil, err
	}
	vk.getDeviceQueue(d.device, d.family, 0, &d.queue)
	return d, nil
}

func hasExtension(pd uintptr, name string) bool {
	var n uint32
	vk.enumerateDeviceExtensions(pd, nil, &n, nil)
	if n == 0 {
		return false
	}
	props := make([]byte, 260*n)
	vk.enumerateDeviceExtensions(pd, nil, &n, unsafe.Pointer(&props[0]))
	for i := range int(n) {
		p := props[260*i : 260*i+256]
		if k := bytes.IndexByte(p, 0); k >= 0 && string(p[:k]) == name {
			return true
		}
	}
	return false
}

func graphicsFamily(pd uintptr) (uint32, bool) {
	var n uint32
	vk.getQueueFamilyProperties(pd, &n, nil)
	if n == 0 {
		return 0, false
	}
	props := make([]uint32, 6*n)
	vk.getQueueFamilyProperties(pd, &n, unsafe.Pointer(&props[0]))
	for i := range n {
		if props[6*i]&1 != 0 && props[6*i+1] > 0 {
			return i, true
		}
	}
	return 0, false
}

// Name returns the device's name.
func (d *Device) Name() string { return d.name }

// Demote reports whether the device demotes invocations to helpers
// (OpDemoteToHelperInvocation), which Open enables where it can.
func (d *Device) Demote() bool { return d.demote }

// CPU reports whether the device is a CPU's.
func (d *Device) CPU() bool { return d.cpu }

// Close releases the device.
func (d *Device) Close() {
	if d.device != 0 {
		vk.destroyDevice(d.device, nil)
		d.device = 0
	}
	if d.instance != 0 {
		vk.destroyInstance(d.instance, nil)
		d.instance = 0
	}
}

func (d *Device) memoryType(bits, want uint32) (uint32, error) {
	for i, flags := range d.memTypes {
		if bits&(1<<i) != 0 && flags&want == want {
			return uint32(i), nil
		}
	}
	return 0, fmt.Errorf("vktest: no memory of flags %#x", want)
}

// frame is what a draw makes, which release destroys.
type frame struct {
	d     *Device
	frees []func()
	err   error
}

func (f *frame) release() {
	for i := len(f.frees) - 1; i >= 0; i-- {
		f.frees[i]()
	}
}

// ok records a failure, and reports whether there was none so far.
func (f *frame) ok(r int32, what string) bool {
	if f.err == nil {
		f.err = check(r, what)
	}
	return f.err == nil
}

func (f *frame) alloc(req memoryRequirements, flags uint32) uintptr {
	if f.err != nil {
		return 0
	}
	ti, err := f.d.memoryType(req.typeBits, flags)
	if err != nil {
		f.err = err
		return 0
	}
	var mem uintptr
	if !f.ok(vk.allocateMemory(f.d.device, &memoryAllocateInfo{sType: sTypeMemoryAllocateInfo, size: req.size, typeIndx: ti}, nil, &mem), "vkAllocateMemory") {
		return 0
	}
	f.frees = append(f.frees, func() { vk.freeMemory(f.d.device, mem, nil) })
	return mem
}

// buffer returns a host visible buffer of usage holding data, or of size
// zeros.
func (f *frame) buffer(usage uint32, size int, data []byte) (uintptr, uintptr) {
	if f.err != nil {
		return 0, 0
	}
	size = max(size, len(data), 16)
	var buf uintptr
	bci := &bufferCreateInfo{sType: sTypeBufferCreateInfo, size: uint64(size), usage: usage}
	if !f.ok(vk.createBuffer(f.d.device, bci, nil, &buf), "vkCreateBuffer") {
		return 0, 0
	}
	f.frees = append(f.frees, func() { vk.destroyBuffer(f.d.device, buf, nil) })
	var req memoryRequirements
	vk.getBufferMemoryRequirements(f.d.device, buf, &req)
	mem := f.alloc(req, memHostVisible|memHostCoherent)
	if f.err != nil || !f.ok(vk.bindBufferMemory(f.d.device, buf, mem, 0), "vkBindBufferMemory") {
		return 0, 0
	}
	var p unsafe.Pointer
	if !f.ok(vk.mapMemory(f.d.device, mem, 0, uint64(size), 0, &p), "vkMapMemory") {
		return 0, 0
	}
	dst := unsafe.Slice((*byte)(p), size)
	clear(dst)
	copy(dst, data)
	vk.unmapMemory(f.d.device, mem)
	return buf, mem
}

// image returns an image of RGBA floats and its view.
func (f *frame) image(w, h int, usage uint32) (uintptr, uintptr) {
	if f.err != nil {
		return 0, 0
	}
	var img uintptr
	ici := &imageCreateInfo{sType: sTypeImageCreateInfo, imageType: 1, format: formatRGBA32F,
		extent: extent3D{uint32(w), uint32(h), 1}, mips: 1, layers: 1, samples: 1, usage: usage}
	if !f.ok(vk.createImage(f.d.device, ici, nil, &img), "vkCreateImage") {
		return 0, 0
	}
	f.frees = append(f.frees, func() { vk.destroyImage(f.d.device, img, nil) })
	var req memoryRequirements
	vk.getImageMemoryRequirements(f.d.device, img, &req)
	mem := f.alloc(req, memDeviceLocal)
	if f.err != nil || !f.ok(vk.bindImageMemory(f.d.device, img, mem, 0), "vkBindImageMemory") {
		return 0, 0
	}
	var view uintptr
	vci := &imageViewCreateInfo{sType: sTypeImageViewCreateInfo, image: img, viewType: 1, format: formatRGBA32F,
		subresource: subresourceRange{aspect: 1, levels: 1, layers: 1}}
	if !f.ok(vk.createImageView(f.d.device, vci, nil, &view), "vkCreateImageView") {
		return 0, 0
	}
	f.frees = append(f.frees, func() { vk.destroyImageView(f.d.device, view, nil) })
	return img, view
}

func (f *frame) module(code []uint32) uintptr {
	if f.err != nil {
		return 0
	}
	var m uintptr
	smci := &shaderModuleCreateInfo{sType: sTypeShaderModuleCreateInfo, size: uintptr(4 * len(code)), code: &code[0]}
	if !f.ok(vk.createShaderModule(f.d.device, smci, nil, &m), "vkCreateShaderModule") {
		return 0
	}
	f.frees = append(f.frees, func() { vk.destroyShaderModule(f.d.device, m, nil) })
	return m
}

func barrier(cmd, img uintptr, srcAccess, dstAccess, oldLayout, newLayout, srcStage, dstStage uint32) {
	b := &imageMemoryBarrier{sType: sTypeImageMemoryBarrier, srcAccess: srcAccess, dstAccess: dstAccess,
		oldLayout: oldLayout, newLayout: newLayout, srcFamily: queueFamilyIgnore, dstFamily: queueFamilyIgnore,
		image: img, subresource: subresourceRange{aspect: 1, levels: 1, layers: 1}}
	vk.cmdPipelineBarrier(cmd, srcStage, dstStage, 0, 0, nil, 0, nil, 1, b)
}

// Render draws dr and returns the target's pixels, RGBA floats, rows
// from the top.
func (d *Device) Render(dr *Draw) ([]float32, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f := &frame{d: d}
	defer f.release()
	dev := d.device
	w, h := dr.Width, dr.Height

	// The images the shaders read, uploaded from buffers.
	type upload struct {
		img, buf uintptr
		w, h     int
	}
	var uploads []upload
	transparent := &Image{W: 1, H: 1, Pix: make([]float32, 4)}
	var views [5]uintptr
	for i := range views {
		im := transparent
		if i < 4 && dr.Images[i] != nil {
			im = dr.Images[i]
		}
		img, view := f.image(im.W, im.H, imageUsageSampled|imageUsageTransferDst)
		data := unsafe.Slice((*byte)(unsafe.Pointer(&im.Pix[0])), 4*len(im.Pix))
		buf, _ := f.buffer(bufferUsageTransferSrc, 0, data)
		uploads = append(uploads, upload{img, buf, im.W, im.H})
		views[i] = view
	}
	var sampler uintptr
	if f.err == nil && f.ok(vk.createSampler(dev, &samplerCreateInfo{sType: sTypeSamplerCreateInfo, addrU: 2, addrV: 2, addrW: 2, maxLod: 0}, nil, &sampler), "vkCreateSampler") {
		f.frees = append(f.frees, func() { vk.destroySampler(dev, sampler, nil) })
	}
	ubo, _ := f.buffer(bufferUsageUniform, 0, dr.Uniforms)
	target, targetView := f.image(w, h, imageUsageColor|imageUsageTransferSrc)
	readback, readMem := f.buffer(bufferUsageTransferDst, 16*w*h, nil)

	// The layouts: set 0 the renderer's (a sampler2D at binding 1), set 1
	// the shader's (its uniforms, then its images).
	var set0, set1 uintptr
	b0 := []descriptorSetLayoutBinding{{binding: 1, descType: descSampler, count: 1, stages: stageFragment}}
	b1 := []descriptorSetLayoutBinding{{binding: 0, descType: descUniform, count: 1, stages: stageFragment}}
	for i := range 4 {
		b1 = append(b1, descriptorSetLayoutBinding{binding: uint32(1 + i), descType: descSampler, count: 1, stages: stageFragment})
	}
	for _, s := range []struct {
		out      *uintptr
		bindings []descriptorSetLayoutBinding
	}{{&set0, b0}, {&set1, b1}} {
		if f.err != nil {
			break
		}
		ci := &descriptorSetLayoutCreateInfo{sType: sTypeDescriptorSetLayout, count: uint32(len(s.bindings)), bindings: &s.bindings[0]}
		if f.ok(vk.createDescriptorSetLayout(dev, ci, nil, s.out), "vkCreateDescriptorSetLayout") {
			l := *s.out
			f.frees = append(f.frees, func() { vk.destroyDescriptorSetLayout(dev, l, nil) })
		}
	}
	setLayouts := []uintptr{set0, set1}
	push := &pushConstantRange{stages: stageVertex | stageFragment, size: uint32(max(len(dr.Push), 16))}
	var layout uintptr
	if f.err == nil && f.ok(vk.createPipelineLayout(dev, &pipelineLayoutCreateInfo{sType: sTypePipelineLayout, setCount: 2, sets: &setLayouts[0], pushCount: 1, pushRanges: push}, nil, &layout), "vkCreatePipelineLayout") {
		f.frees = append(f.frees, func() { vk.destroyPipelineLayout(dev, layout, nil) })
	}

	att := &attachmentDescription{format: formatRGBA32F, samples: 1, load: 1, store: 0, stencilLoad: 2, stencilStore: 1,
		initial: layoutUndefined, final: layoutTransferSrc}
	ref := &attachmentReference{0, layoutColor}
	sub := &subpassDescription{colorCount: 1, colors: ref}
	var pass uintptr
	if f.err == nil && f.ok(vk.createRenderPass(dev, &renderPassCreateInfo{sType: sTypeRenderPass, attachmentCount: 1, attachments: att, subpassCount: 1, subpasses: sub}, nil, &pass), "vkCreateRenderPass") {
		f.frees = append(f.frees, func() { vk.destroyRenderPass(dev, pass, nil) })
	}
	var fb uintptr
	if f.err == nil && f.ok(vk.createFramebuffer(dev, &framebufferCreateInfo{sType: sTypeFramebuffer, renderPass: pass, attachmentCount: 1, attachments: &targetView, width: uint32(w), height: uint32(h), layer: 1}, nil, &fb), "vkCreateFramebuffer") {
		f.frees = append(f.frees, func() { vk.destroyFramebuffer(dev, fb, nil) })
	}

	vs, fs := f.module(dr.Vertex), f.module(dr.Fragment)
	main := append([]byte("main"), 0)
	stages := []shaderStageCreateInfo{
		{sType: sTypePipelineShaderStage, stage: stageVertex, module: vs, name: &main[0]},
		{sType: sTypePipelineShaderStage, stage: stageFragment, module: fs, name: &main[0]},
	}
	vp := &viewport{0, 0, float32(w), float32(h), 0, 1}
	sc := &rect2D{0, 0, uint32(w), uint32(h)}
	blend := &colorBlendAttachmentState{writeMask: 0xf}
	gpci := &graphicsPipelineCreateInfo{
		sType: sTypeGraphicsPipeline, stageCount: 2, stages: &stages[0],
		vertexInput:   &vertexInputStateCreateInfo{sType: sTypePipelineVertexInput},
		inputAssembly: &inputAssemblyStateCreateInfo{sType: sTypePipelineInputAssembly, topology: 3},
		viewport:      &viewportStateCreateInfo{sType: sTypePipelineViewport, viewportCount: 1, viewports: vp, scissorCount: 1, scissors: sc},
		rasterization: &rasterizationStateCreateInfo{sType: sTypePipelineRasterization, lineWidth: 1},
		multisample:   &multisampleStateCreateInfo{sType: sTypePipelineMultisample, samples: 1},
		colorBlend:    &colorBlendStateCreateInfo{sType: sTypePipelineColorBlend, count: 1, attachments: blend},
		layout:        layout, renderPass: pass, baseIndex: -1,
	}
	var pipeline uintptr
	if f.err == nil && f.ok(vk.createGraphicsPipelines(dev, 0, 1, gpci, nil, &pipeline), "vkCreateGraphicsPipelines") {
		f.frees = append(f.frees, func() { vk.destroyPipeline(dev, pipeline, nil) })
	}

	sizes := []descriptorPoolSize{{descSampler, 5}, {descUniform, 1}}
	var pool uintptr
	if f.err == nil && f.ok(vk.createDescriptorPool(dev, &descriptorPoolCreateInfo{sType: sTypeDescriptorPool, maxSets: 2, count: 2, sizes: &sizes[0]}, nil, &pool), "vkCreateDescriptorPool") {
		f.frees = append(f.frees, func() { vk.destroyDescriptorPool(dev, pool, nil) })
	}
	sets := make([]uintptr, 2)
	if f.err == nil {
		f.ok(vk.allocateDescriptorSets(dev, &descriptorSetAllocateInfo{sType: sTypeDescriptorSetAllocateInfo, pool: pool, count: 2, layouts: &setLayouts[0]}, &sets[0]), "vkAllocateDescriptorSets")
	}
	if f.err != nil {
		return nil, f.err
	}
	infos := make([]descriptorImageInfo, 5)
	for i := range infos {
		infos[i] = descriptorImageInfo{sampler: sampler, view: views[(i+4)%5], layout: layoutShaderRead}
	}
	bufInfo := &descriptorBufferInfo{buffer: ubo, rng: ^uint64(0)}
	writes := []writeDescriptorSet{
		{sType: sTypeWriteDescriptorSet, set: sets[0], binding: 1, count: 1, descType: descSampler, images: &infos[0]},
		{sType: sTypeWriteDescriptorSet, set: sets[1], binding: 0, count: 1, descType: descUniform, buffers: bufInfo},
	}
	for i := range 4 {
		writes = append(writes, writeDescriptorSet{sType: sTypeWriteDescriptorSet, set: sets[1], binding: uint32(1 + i), count: 1, descType: descSampler, images: &infos[1+i]})
	}
	vk.updateDescriptorSets(dev, uint32(len(writes)), &writes[0], 0, nil)

	var cmdPool uintptr
	if !f.ok(vk.createCommandPool(dev, &commandPoolCreateInfo{sType: sTypeCommandPool, family: d.family}, nil, &cmdPool), "vkCreateCommandPool") {
		return nil, f.err
	}
	f.frees = append(f.frees, func() { vk.destroyCommandPool(dev, cmdPool, nil) })
	var cmd uintptr
	if !f.ok(vk.allocateCommandBuffers(dev, &commandBufferAllocateInfo{sType: sTypeCommandBufferAllocate, pool: cmdPool, count: 1}, &cmd), "vkAllocateCommandBuffers") {
		return nil, f.err
	}
	vk.beginCommandBuffer(cmd, &commandBufferBeginInfo{sType: sTypeCommandBufferBegin, flags: 1})
	for _, u := range uploads {
		barrier(cmd, u.img, 0, accessTransferWr, layoutUndefined, layoutTransferDst, pipeTopOfPipe, pipeTransfer)
		region := &bufferImageCopy{layers: 1, aspect: 1, extent: extent3D{uint32(u.w), uint32(u.h), 1}}
		vk.cmdCopyBufferToImage(cmd, u.buf, u.img, layoutTransferDst, 1, region)
		barrier(cmd, u.img, accessTransferWr, accessShaderRead, layoutTransferDst, layoutShaderRead, pipeTransfer, pipeFragment)
	}
	clearColor := &[4]float32{}
	vk.cmdBeginRenderPass(cmd, &renderPassBeginInfo{sType: sTypeRenderPassBegin, renderPass: pass, fb: fb, area: *sc, clearCount: 1, clears: clearColor}, 0)
	vk.cmdBindPipeline(cmd, 0, pipeline)
	vk.cmdBindDescriptorSets(cmd, 0, layout, 0, 2, &sets[0], 0, nil)
	if len(dr.Push) > 0 {
		vk.cmdPushConstants(cmd, layout, stageVertex|stageFragment, 0, uint32(len(dr.Push)), unsafe.Pointer(&dr.Push[0]))
	}
	vk.cmdDraw(cmd, 3, 1, 0, 0)
	vk.cmdEndRenderPass(cmd)
	// The render pass leaves the target for copies, but not its writes.
	barrier(cmd, target, accessColorWrite, accessTransferRd, layoutTransferSrc, layoutTransferSrc, pipeColorOutput, pipeTransfer)
	region := &bufferImageCopy{layers: 1, aspect: 1, extent: extent3D{uint32(w), uint32(h), 1}}
	vk.cmdCopyImageToBuffer(cmd, target, layoutTransferSrc, readback, 1, region)
	vk.cmdPipelineBarrier(cmd, pipeTransfer, pipeHost, 0, 1, unsafe.Pointer(&memoryBarrier{sType: sTypeMemoryBarrier, srcAccess: accessTransferWr, dstAccess: accessHostRead}), 0, nil, 0, nil)
	if !f.ok(vk.endCommandBuffer(cmd), "vkEndCommandBuffer") {
		return nil, f.err
	}
	if !f.ok(vk.queueSubmit(d.queue, 1, &submitInfo{sType: sTypeSubmitInfo, commandCount: 1, commands: &cmd}, 0), "vkQueueSubmit") {
		return nil, f.err
	}
	if !f.ok(vk.queueWaitIdle(d.queue), "vkQueueWaitIdle") {
		return nil, f.err
	}
	var p unsafe.Pointer
	if !f.ok(vk.mapMemory(dev, readMem, 0, uint64(16*w*h), 0, &p), "vkMapMemory") {
		return nil, f.err
	}
	out := make([]float32, 4*w*h)
	copy(out, unsafe.Slice((*float32)(p), 4*w*h))
	vk.unmapMemory(dev, readMem)
	return out, nil
}
