//go:build windows && (amd64 || arm64)

package windows

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

const smSwapButton = 23 // SM_SWAPBUTTON

// FILEDESCRIPTORW
type fileDescriptor struct {
	Flags      uint32
	_          [32]byte // class, icon size and position
	Attributes uint32
	_          [24]byte // times
	SizeHigh   uint32
	SizeLow    uint32
	Name       [260]uint16
}

// fileOffer renders FileContents, a stream for each promised file. The
// other formats of a file drag are plain bytes, with ordinary providers.
type fileOffer struct {
	data       uintptr // the dragDataObject
	files      []offeredFile
	source     *oleDragSource
	wake       func()
	openStream *syscall.LazyProc
}

type offeredFile struct {
	platform.FilePromise
	ready chan struct{}
	path  string
	err   error
}

// FileDragStarter returns the optional native entry point for this surface.
func FileDragStarter(target platform.Surface) platform.FileDrag {
	if s, ok := target.(*surface); ok {
		return s.startFileDrag
	}
	return nil
}

func (s *surface) startFileDrag(r platform.DragRequest, files []platform.FilePromise) {
	if !primaryButtonDown() {
		r.Done(transfer.Result{Canceled: true})
		return
	}
	source := &oleDragSource{}
	data, err := newFileDragData(r, source, files, s.w.b.Wake)
	if err != nil {
		r.Done(transfer.Result{Err: err})
		return
	}
	s.runDataDrag(r, data, source)
}

// primaryButtonDown asks for the physical button that acts as the left one,
// as GetAsyncKeyState ignores that the user swapped them.
func primaryButtonDown() bool {
	button := uintptr(1) // VK_LBUTTON
	if swapped, _, _ := procGetSystemMetrics.Call(smSwapButton); swapped != 0 {
		button = 2 // VK_RBUTTON
	}
	keys, _, _ := procGetAsyncKeyState.Call(button)
	return keys&0x8000 != 0
}

func newFileDragData(r platform.DragRequest, source *oleDragSource, files []platform.FilePromise, wake func()) (uintptr, error) {
	descriptors, err := filePromiseDescriptors(files)
	if err != nil {
		return 0, err
	}
	openStream := shlwapi.NewProc("SHCreateStreamOnFileEx")
	if err := openStream.Find(); err != nil {
		return 0, err
	}
	groupFormat := uint16(registerClipboardFormat("FileGroupDescriptorW"))
	contentsFormat := uint16(registerClipboardFormat("FileContents"))
	loopFormat := uint16(registerClipboardFormat("InShellDragLoop"))
	if groupFormat == 0 || contentsFormat == 0 || loopFormat == 0 {
		return 0, fmt.Errorf("mygo: cannot register Windows file drag formats")
	}
	dropOnce.Do(initDropTarget)
	data := newDragData(r)
	d := dragObjects[data]
	d.formats = []uint16{groupFormat, loopFormat}
	d.providers[groupFormat] = func() ([]byte, error) { return descriptors, nil }
	d.providers[loopFormat] = func() ([]byte, error) {
		if source.dropped {
			return make([]byte, 4), nil
		}
		return []byte{1, 0, 0, 0}, nil
	}
	offer := &fileOffer{data: data, source: source, wake: wake, openStream: openStream}
	for _, file := range files {
		offer.files = append(offer.files, offeredFile{FilePromise: file})
	}
	d.contents = formatEtc{Format: contentsFormat, Aspect: dvaspectContent, Index: -1, Tymed: tymedStream}
	d.fileData = offer.getData
	d.onRelease = func() {
		for _, file := range files {
			file.Release()
		}
	}
	return data, nil
}

func (o *fileOffer) getData(f formatEtc, m *stgMedium) uintptr {
	if f.Device != 0 || f.Aspect != dvaspectContent || f.Tymed&tymedStream == 0 ||
		f.Index < -1 || int(f.Index) >= len(o.files) {
		return dvFormatEtc
	}
	if m == nil { // about the contents as a whole (-1) or a file's
		return sOK
	}
	// Some targets try to read the stream while hovering.
	if f.Index == -1 || !o.source.dropped || o.source.canceled {
		return dvFormatEtc
	}
	file := &o.files[f.Index]
	if !file.stage(o.source, o.wake) || file.Canceled() {
		return eFail
	}
	err := file.err
	if err == nil {
		err = openFilePromiseStream(o.openStream, o.data, file.path, m)
	}
	if err != nil {
		dragObjects[o.data].err = err
		return eFail
	}
	return sOK
}

// Explorer can ask for the same file again, even from the nested message
// loop. Share one write and open an independent stream for each request.
func (file *offeredFile) stage(source *oleDragSource, wake func()) bool {
	if file.ready == nil {
		file.ready = make(chan struct{})
		if err := file.StageForStream(func(path string, err error) {
			file.path, file.err = path, err
			close(file.ready)
			wake()
		}); err != nil {
			file.err = err
			close(file.ready)
		}
	}
	for !source.canceled {
		select {
		case <-file.ready:
			return true
		default:
		}
		// OLE calls GetData on the UI thread. Keep dispatching messages
		// so the application can report progress and process cancellation.
		if !step(infinite) {
			return false
		}
	}
	return false
}

func openFilePromiseStream(openStream *syscall.LazyProc, data uintptr, path string, medium *stgMedium) error {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var stream uintptr
	hr, _, _ := openStream.Call(uintptr(unsafe.Pointer(name)), 0x40, 0, 0, 0,
		uintptr(unsafe.Pointer(&stream))) // STGM_READ | STGM_SHARE_DENY_NONE
	if failed(hr) {
		return hresultError("SHCreateStreamOnFileEx", hr)
	}
	if hr := comCall(stream, 5, 0, 2, 0); failed(hr) { // IStream::Seek(0, STREAM_SEEK_END)
		release(stream)
		return hresultError("IStream::Seek", hr)
	}
	// ReleaseStgMedium releases the stream before this reference to the
	// data object, which keeps the backing file alive.
	addRef(data)
	*medium = stgMedium{Tymed: tymedStream, Handle: stream, UnkForRelease: data}
	return nil
}

// filePromiseDescriptors encodes a FILEGROUPDESCRIPTORW.
func filePromiseDescriptors(files []platform.FilePromise) ([]byte, error) {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(files)))
	for _, file := range files {
		d := fileDescriptor{
			Flags:      0x80000004, // FD_UNICODE | FD_ATTRIBUTES
			Attributes: 0x80,       // FILE_ATTRIBUTE_NORMAL
		}
		name := utf16z(file.Name)
		if !validFileName(file.Name) || len(name) > len(d.Name) {
			return nil, fmt.Errorf("mygo: invalid Windows promised filename %q", file.Name)
		}
		copy(d.Name[:], name)
		if file.Size > 0 {
			d.Flags |= 0x40 // FD_FILESIZE
			d.SizeHigh, d.SizeLow = uint32(file.Size>>32), uint32(file.Size)
		}
		b = append(b, unsafe.Slice((*byte)(unsafe.Pointer(&d)), unsafe.Sizeof(d))...)
	}
	return b, nil
}

// validFileName reports whether every Windows version can create name.
// IsLocal follows the host's rules for names like NUL.txt, so check the
// stem too.
func validFileName(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.TrimRight(stem, " ")
	return filepath.IsLocal(name) && (stem == "" || filepath.IsLocal(stem)) &&
		!strings.ContainsAny(name, "/\\:*?\"<>|") &&
		!strings.ContainsFunc(name, func(r rune) bool { return r < 32 }) &&
		strings.TrimRight(name, ". ") == name
}
