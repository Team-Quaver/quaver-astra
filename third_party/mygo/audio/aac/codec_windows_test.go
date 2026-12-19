//go:build windows

package aac

import (
	"reflect"
	"testing"
	"unsafe"
)

func TestMediaFoundationGUIDsAndVtables(t *testing.T) {
	guidTests := []struct {
		name string
		got  windowsGUID
		want windowsGUID
	}{
		{"CLSID_CMSAACDecMFT", clsidCMSAACDecMFT, windowsGUID{Data1: 0x32d186a7, Data2: 0x218f, Data3: 0x4c75, Data4: [8]byte{0x88, 0x76, 0xdd, 0x77, 0x27, 0x3a, 0x89, 0x99}}},
		{"IID_IMFTransform", iidIMFTransform, windowsGUID{Data1: 0xbf94c121, Data2: 0x5b05, Data3: 0x4e6f, Data4: [8]byte{0x80, 0x00, 0xba, 0x59, 0x89, 0x61, 0x41, 0x4d}}},
		{"MF_MT_MAJOR_TYPE", mfMTMajorType, windowsGUID{Data1: 0x48eba18e, Data2: 0xf8c9, Data3: 0x4687, Data4: [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}},
		{"MF_MT_SUBTYPE", mfMTSubtype, windowsGUID{Data1: 0xf7e34c9a, Data2: 0x42e8, Data3: 0x4714, Data4: [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}},
		{"MF_MT_AUDIO_NUM_CHANNELS", mfMTAudioNumChannels, windowsGUID{Data1: 0x37e48bf5, Data2: 0x645e, Data3: 0x4c5b, Data4: [8]byte{0x89, 0xde, 0xad, 0xa9, 0xe2, 0x9b, 0x69, 0x6a}}},
		{"MF_MT_AUDIO_SAMPLES_PER_SECOND", mfMTAudioSamplesPerSecond, windowsGUID{Data1: 0x5faeeae7, Data2: 0x0290, Data3: 0x4c31, Data4: [8]byte{0x9e, 0x8a, 0xc5, 0x34, 0xf6, 0x8d, 0x9d, 0xba}}},
		{"MF_MT_AUDIO_BITS_PER_SAMPLE", mfMTAudioBitsPerSample, windowsGUID{Data1: 0xf2deb57f, Data2: 0x40fa, Data3: 0x4764, Data4: [8]byte{0xaa, 0x33, 0xed, 0x4f, 0x2d, 0x1f, 0xf6, 0x69}}},
		{"MF_MT_AUDIO_BLOCK_ALIGNMENT", mfMTAudioBlockAlignment, windowsGUID{Data1: 0x322de230, Data2: 0x9eeb, Data3: 0x43bd, Data4: [8]byte{0xab, 0x7a, 0xff, 0x41, 0x22, 0x51, 0x54, 0x1d}}},
		{"MF_MT_AUDIO_AVG_BYTES_PER_SECOND", mfMTAudioAvgBytesPerSecond, windowsGUID{Data1: 0x1aab75c8, Data2: 0xcfef, Data3: 0x451c, Data4: [8]byte{0xab, 0x95, 0xac, 0x03, 0x4b, 0x8e, 0x17, 0x31}}},
		{"MFAudioFormat_AAC", mfaudioAAC, windowsGUID{Data1: 0x1610, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}}},
		{"MFAudioFormat_Float", mfaudioFloat, windowsGUID{Data1: 3, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}}},
		{"MFAudioFormat_PCM", mfaudioPCM, windowsGUID{Data1: 1, Data3: 0x10, Data4: [8]byte{0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}}},
	}
	for _, test := range guidTests {
		if test.got != test.want {
			t.Errorf("%s = %#v, want %#v", test.name, test.got, test.want)
		}
	}

	indices := map[string]uintptr{
		"IUnknown.QueryInterface":             comQueryInterface,
		"IUnknown.Release":                    comRelease,
		"IMFAttributes.GetItem":               attrGetItem,
		"IMFAttributes.GetItemType":           attrGetItemType,
		"IMFAttributes.CompareItem":           attrCompareItem,
		"IMFAttributes.Compare":               attrCompare,
		"IMFAttributes.GetUINT32":             attrGetUINT32,
		"IMFAttributes.GetUINT64":             attrGetUINT64,
		"IMFAttributes.GetDouble":             attrGetDouble,
		"IMFAttributes.GetGUID":               attrGetGUID,
		"IMFAttributes.GetStringLength":       attrGetStringLen,
		"IMFAttributes.GetString":             attrGetString,
		"IMFAttributes.GetAllocatedString":    attrGetAllocStr,
		"IMFAttributes.GetBlobSize":           attrGetBlobSize,
		"IMFAttributes.GetBlob":               attrGetBlob,
		"IMFAttributes.GetAllocatedBlob":      attrGetAllocBlob,
		"IMFAttributes.GetUnknown":            attrGetUnknown,
		"IMFAttributes.SetItem":               attrSetItem,
		"IMFAttributes.DeleteItem":            attrDeleteItem,
		"IMFAttributes.DeleteAllItems":        attrDeleteAll,
		"IMFAttributes.SetUINT32":             attrSetUINT32,
		"IMFAttributes.SetUINT64":             attrSetUINT64,
		"IMFAttributes.SetDouble":             attrSetDouble,
		"IMFAttributes.SetGUID":               attrSetGUID,
		"IMFAttributes.SetString":             attrSetString,
		"IMFAttributes.SetBlob":               attrSetBlob,
		"IMFAttributes.SetUnknown":            attrSetUnknown,
		"IMFAttributes.LockStore":             attrLockStore,
		"IMFAttributes.UnlockStore":           attrUnlockStore,
		"IMFAttributes.GetCount":              attrGetCount,
		"IMFAttributes.GetItemByIndex":        attrGetItemIndex,
		"IMFAttributes.CopyAllItems":          attrCopyAll,
		"IMFMediaBuffer.Lock":                 bufferLock,
		"IMFMediaBuffer.Unlock":               bufferUnlock,
		"IMFMediaBuffer.GetCurrentLength":     bufferGetCurrentLength,
		"IMFMediaBuffer.SetCurrentLength":     bufferSetCurrentLength,
		"IMFMediaBuffer.GetMaxLength":         bufferGetMaxLength,
		"IMFSample.ConvertToContiguousBuffer": sampleConvertToContiguousBuffer,
		"IMFSample.AddBuffer":                 sampleAddBuffer,
		"IMFSample.GetTotalLength":            sampleGetTotalLength,
		"IMFTransform.GetInputStreamInfo":     transformGetInputStreamInfo,
		"IMFTransform.GetOutputStreamInfo":    transformGetOutputStreamInfo,
		"IMFTransform.GetOutputAvailableType": transformGetOutputAvailableType,
		"IMFTransform.SetInputType":           transformSetInputType,
		"IMFTransform.SetOutputType":          transformSetOutputType,
		"IMFTransform.GetOutputCurrentType":   transformGetOutputCurrentType,
		"IMFTransform.ProcessMessage":         transformProcessMessage,
		"IMFTransform.ProcessInput":           transformProcessInput,
		"IMFTransform.ProcessOutput":          transformProcessOutput,
	}
	want := map[string]uintptr{
		"IUnknown.QueryInterface": 0, "IUnknown.Release": 2,
		"IMFAttributes.GetItem": 3, "IMFAttributes.GetItemType": 4, "IMFAttributes.CompareItem": 5, "IMFAttributes.Compare": 6,
		"IMFAttributes.GetUINT32": 7, "IMFAttributes.GetUINT64": 8, "IMFAttributes.GetDouble": 9, "IMFAttributes.GetGUID": 10,
		"IMFAttributes.GetStringLength": 11, "IMFAttributes.GetString": 12, "IMFAttributes.GetAllocatedString": 13, "IMFAttributes.GetBlobSize": 14, "IMFAttributes.GetBlob": 15, "IMFAttributes.GetAllocatedBlob": 16, "IMFAttributes.GetUnknown": 17,
		"IMFAttributes.SetItem": 18, "IMFAttributes.DeleteItem": 19, "IMFAttributes.DeleteAllItems": 20, "IMFAttributes.SetUINT32": 21, "IMFAttributes.SetUINT64": 22, "IMFAttributes.SetDouble": 23, "IMFAttributes.SetGUID": 24, "IMFAttributes.SetString": 25, "IMFAttributes.SetBlob": 26, "IMFAttributes.SetUnknown": 27, "IMFAttributes.LockStore": 28, "IMFAttributes.UnlockStore": 29, "IMFAttributes.GetCount": 30, "IMFAttributes.GetItemByIndex": 31, "IMFAttributes.CopyAllItems": 32,
		"IMFMediaBuffer.Lock": 3, "IMFMediaBuffer.Unlock": 4, "IMFMediaBuffer.GetCurrentLength": 5, "IMFMediaBuffer.SetCurrentLength": 6, "IMFMediaBuffer.GetMaxLength": 7,
		"IMFSample.ConvertToContiguousBuffer": 41, "IMFSample.AddBuffer": 42, "IMFSample.GetTotalLength": 45,
		"IMFTransform.GetInputStreamInfo": 6, "IMFTransform.GetOutputStreamInfo": 7, "IMFTransform.GetOutputAvailableType": 14, "IMFTransform.SetInputType": 15, "IMFTransform.GetOutputCurrentType": 18, "IMFTransform.SetOutputType": 16, "IMFTransform.ProcessMessage": 23, "IMFTransform.ProcessInput": 24, "IMFTransform.ProcessOutput": 25,
	}
	if !reflect.DeepEqual(indices, want) {
		t.Fatalf("vtable indices = %#v, want %#v", indices, want)
	}
	if mftMessageCommandDrain != 1 || mftOutputStreamProvidesSamples != 0x100 || mftOutputStreamCanProvideSamples != 0x200 || mfENotAccepting != 0xc00d36b5 || mfETransformStreamChange != 0xc00d6d61 || mfENeedMoreInput != 0xc00d6d72 || mftOutputDataBufferFormatChange != 0x100 || mftOutputDataBufferNoSample != 0x300 || mftOutputDataBufferStatusMask != 0x300 || mftOutputDataBufferIncomplete != 0x01000000 {
		t.Fatal("Media Foundation stream flags or HRESULT constants changed")
	}
	if unsafe.Sizeof(heaacWaveInfo{}) != 12 || unsafe.Sizeof(mftOutputStreamInfo{}) != 12 {
		t.Fatalf("unexpected Media Foundation struct sizes: HEAACWAVEINFO=%d streamInfo=%d", unsafe.Sizeof(heaacWaveInfo{}), unsafe.Sizeof(mftOutputStreamInfo{}))
	}
}

func TestHEAACUserDataPrefix(t *testing.T) {
	asc := []byte{0x12, 0x10}
	got := heaacUserData(aacConfig{rate: 44100, channels: 2}, asc)
	want := append([]byte{0, 0, 0xfe, 0, 0, 0, 0, 0, 0, 0, 0, 0}, asc...)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("HEAACWAVEINFO + ASC = %x, want %x", got, want)
	}
}
