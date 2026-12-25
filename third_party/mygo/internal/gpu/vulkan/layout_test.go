//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"testing"
	"unsafe"
)

// TestLayouts checks the sizes of the structs passed to Vulkan against
// vulkan_core.h's on 64-bit systems (sizeof, as GCC computes them).
func TestLayouts(t *testing.T) {
	for _, c := range []struct {
		name      string
		got, want uintptr
	}{
		{"applicationInfo", unsafe.Sizeof(applicationInfo{}), 48},
		{"instanceCreateInfo", unsafe.Sizeof(instanceCreateInfo{}), 64},
		{"deviceQueueCreateInfo", unsafe.Sizeof(deviceQueueCreateInfo{}), 40},
		{"deviceCreateInfo", unsafe.Sizeof(deviceCreateInfo{}), 72},
		{"physicalDeviceFeatures2", unsafe.Sizeof(physicalDeviceFeatures2{}), 240},
		{"dynamicRenderingFeatures", unsafe.Sizeof(dynamicRenderingFeatures{}), 24},
		{"physicalDeviceProperties", unsafe.Sizeof(physicalDeviceProperties{}), 824},
		{"queueFamilyProperties", unsafe.Sizeof(queueFamilyProperties{}), 24},
		{"physicalDeviceMemoryProperties", unsafe.Sizeof(physicalDeviceMemoryProperties{}), 520},
		{"extensionProperties", unsafe.Sizeof(extensionProperties{}), 260},
		{"memoryAllocateInfo", unsafe.Sizeof(memoryAllocateInfo{}), 32},
		{"memoryRequirements", unsafe.Sizeof(memoryRequirements{}), 24},
		{"mappedMemoryRange", unsafe.Sizeof(mappedMemoryRange{}), 40},
		{"bufferCreateInfo", unsafe.Sizeof(bufferCreateInfo{}), 56},
		{"imageCreateInfo", unsafe.Sizeof(imageCreateInfo{}), 88},
		{"imageViewCreateInfo", unsafe.Sizeof(imageViewCreateInfo{}), 80},
		{"samplerCreateInfo", unsafe.Sizeof(samplerCreateInfo{}), 80},
		{"shaderModuleCreateInfo", unsafe.Sizeof(shaderModuleCreateInfo{}), 40},
		{"pipelineCacheCreateInfo", unsafe.Sizeof(pipelineCacheCreateInfo{}), 40},
		{"descriptorSetLayoutBinding", unsafe.Sizeof(descriptorSetLayoutBinding{}), 24},
		{"descriptorSetLayoutCreateInfo", unsafe.Sizeof(descriptorSetLayoutCreateInfo{}), 32},
		{"pushConstantRange", unsafe.Sizeof(pushConstantRange{}), 12},
		{"pipelineLayoutCreateInfo", unsafe.Sizeof(pipelineLayoutCreateInfo{}), 48},
		{"descriptorPoolSize", unsafe.Sizeof(descriptorPoolSize{}), 8},
		{"descriptorPoolCreateInfo", unsafe.Sizeof(descriptorPoolCreateInfo{}), 40},
		{"descriptorSetAllocateInfo", unsafe.Sizeof(descriptorSetAllocateInfo{}), 40},
		{"descriptorImageInfo", unsafe.Sizeof(descriptorImageInfo{}), 24},
		{"descriptorBufferInfo", unsafe.Sizeof(descriptorBufferInfo{}), 24},
		{"writeDescriptorSet", unsafe.Sizeof(writeDescriptorSet{}), 64},
		{"specializationMapEntry", unsafe.Sizeof(specializationMapEntry{}), 16},
		{"specializationInfo", unsafe.Sizeof(specializationInfo{}), 32},
		{"pipelineShaderStageCreateInfo", unsafe.Sizeof(pipelineShaderStageCreateInfo{}), 48},
		{"pipelineVertexInputStateCreateInfo", unsafe.Sizeof(pipelineVertexInputStateCreateInfo{}), 48},
		{"pipelineInputAssemblyStateCreateInfo", unsafe.Sizeof(pipelineInputAssemblyStateCreateInfo{}), 32},
		{"pipelineViewportStateCreateInfo", unsafe.Sizeof(pipelineViewportStateCreateInfo{}), 48},
		{"pipelineRasterizationStateCreateInfo", unsafe.Sizeof(pipelineRasterizationStateCreateInfo{}), 64},
		{"pipelineMultisampleStateCreateInfo", unsafe.Sizeof(pipelineMultisampleStateCreateInfo{}), 48},
		{"pipelineColorBlendAttachmentState", unsafe.Sizeof(pipelineColorBlendAttachmentState{}), 32},
		{"pipelineColorBlendStateCreateInfo", unsafe.Sizeof(pipelineColorBlendStateCreateInfo{}), 56},
		{"pipelineDynamicStateCreateInfo", unsafe.Sizeof(pipelineDynamicStateCreateInfo{}), 32},
		{"pipelineRenderingCreateInfo", unsafe.Sizeof(pipelineRenderingCreateInfo{}), 40},
		{"graphicsPipelineCreateInfo", unsafe.Sizeof(graphicsPipelineCreateInfo{}), 144},
		{"commandPoolCreateInfo", unsafe.Sizeof(commandPoolCreateInfo{}), 24},
		{"commandBufferAllocateInfo", unsafe.Sizeof(commandBufferAllocateInfo{}), 32},
		{"commandBufferBeginInfo", unsafe.Sizeof(commandBufferBeginInfo{}), 32},
		{"submitInfo", unsafe.Sizeof(submitInfo{}), 72},
		{"fenceCreateInfo", unsafe.Sizeof(fenceCreateInfo{}), 24},
		{"semaphoreCreateInfo", unsafe.Sizeof(semaphoreCreateInfo{}), 24},
		{"exportSemaphoreCreateInfo", unsafe.Sizeof(exportSemaphoreCreateInfo{}), 24},
		{"semaphoreGetFdInfo", unsafe.Sizeof(semaphoreGetFdInfo{}), 32},
		{"importSemaphoreFdInfo", unsafe.Sizeof(importSemaphoreFdInfo{}), 40},
		{"physicalDeviceExternalSemaphoreInfo", unsafe.Sizeof(physicalDeviceExternalSemaphoreInfo{}), 24},
		{"externalSemaphoreProperties", unsafe.Sizeof(externalSemaphoreProperties{}), 32},
		{"memoryBarrier", unsafe.Sizeof(memoryBarrier{}), 24},
		{"imageMemoryBarrier", unsafe.Sizeof(imageMemoryBarrier{}), 72},
		{"bufferImageCopy", unsafe.Sizeof(bufferImageCopy{}), 56},
		{"imageCopy", unsafe.Sizeof(imageCopy{}), 68},
		{"clearAttachment", unsafe.Sizeof(clearAttachment{}), 24},
		{"clearRect", unsafe.Sizeof(clearRect{}), 24},
		{"renderingAttachmentInfo", unsafe.Sizeof(renderingAttachmentInfo{}), 72},
		{"renderingInfo", unsafe.Sizeof(renderingInfo{}), 72},
		{"externalMemoryImageCreateInfo", unsafe.Sizeof(externalMemoryImageCreateInfo{}), 24},
		{"exportMemoryAllocateInfo", unsafe.Sizeof(exportMemoryAllocateInfo{}), 24},
		{"memoryDedicatedAllocateInfo", unsafe.Sizeof(memoryDedicatedAllocateInfo{}), 32},
		{"memoryGetFdInfo", unsafe.Sizeof(memoryGetFdInfo{}), 32},
		{"importMemoryFdInfo", unsafe.Sizeof(importMemoryFdInfo{}), 24},
		{"memoryFdProperties", unsafe.Sizeof(memoryFdProperties{}), 24},
		{"imageDrmFormatModifierListCreateInfo", unsafe.Sizeof(imageDrmFormatModifierListCreateInfo{}), 32},
		{"imageDrmFormatModifierExplicitCreateInfo", unsafe.Sizeof(imageDrmFormatModifierExplicitCreateInfo{}), 40},
		{"subresourceLayout", unsafe.Sizeof(subresourceLayout{}), 40},
		{"imageSubresource", unsafe.Sizeof(imageSubresource{}), 12},
		{"imageDrmFormatModifierProperties", unsafe.Sizeof(imageDrmFormatModifierProperties{}), 24},
		{"drmFormatModifierPropertiesList", unsafe.Sizeof(drmFormatModifierPropertiesList{}), 32},
		{"drmFormatModifierProperties", unsafe.Sizeof(drmFormatModifierProperties{}), 16},
		{"formatProperties2", unsafe.Sizeof(formatProperties2{}), 32},
		{"physicalDeviceImageFormatInfo2", unsafe.Sizeof(physicalDeviceImageFormatInfo2{}), 40},
		{"physicalDeviceImageDrmFormatModifierInfo", unsafe.Sizeof(physicalDeviceImageDrmFormatModifierInfo{}), 40},
		{"physicalDeviceExternalImageFormatInfo", unsafe.Sizeof(physicalDeviceExternalImageFormatInfo{}), 24},
		{"imageFormatProperties2", unsafe.Sizeof(imageFormatProperties2{}), 48},
		{"externalImageFormatProperties", unsafe.Sizeof(externalImageFormatProperties{}), 32},
		{"viewport", unsafe.Sizeof(viewport{}), 24},
		{"rect2D", unsafe.Sizeof(rect2D{}), 16},
	} {
		if c.got != c.want {
			t.Errorf("%s is %d bytes, Vulkan's %d", c.name, c.got, c.want)
		}
	}
}
