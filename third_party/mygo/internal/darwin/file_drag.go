//go:build darwin && !ios

package darwin

import (
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

const filePromiseDelegateClass = "MyGoFilePromiseDelegate"

var macFilePromises sync.Map // delegate id -> platform.FilePromise

func macFilePromiseClass() id {
	if cls := objc.GetClass(filePromiseDelegateClass); cls != 0 {
		return id(cls)
	}
	return classDef(filePromiseDelegateClass, "NSObject", []string{"NSFilePromiseProviderDelegate"}, []objc.MethodDef{
		method("filePromiseProvider:fileNameForType:", func(self id, _ objc.SEL, _, _ id) id {
			if value, ok := macFilePromises.Load(self); ok {
				return nsString(value.(platform.FilePromise).Name)
			}
			return 0
		}),
		method("filePromiseProvider:writePromiseToURL:completionHandler:", writeMacFilePromise),
		method("dealloc", func(self id, _ objc.SEL) {
			if value, ok := macFilePromises.LoadAndDelete(self); ok {
				value.(platform.FilePromise).Release()
			}
			sendSuper(self, filePromiseDelegateClass, sel("dealloc"))
		}),
	})
}

// FileDragStarter returns the optional native entry point for this surface.
func FileDragStarter(target platform.Surface) platform.FileDrag {
	if s, ok := target.(*surface); ok {
		return s.startFileDrag
	}
	return nil
}

func (s *surface) startFileDrag(r platform.DragRequest, files []platform.FilePromise) {
	if send(class("NSEvent"), "pressedMouseButtons")&1 == 0 {
		r.Done(transfer.Result{Canceled: true})
		return
	}
	withPool(func() {
		items := make([]id, 0, len(files))
		for _, file := range files {
			provider := newMacFilePromise(file)
			if provider == 0 {
				r.Done(transfer.Result{Err: errors.New("mygo: AppKit failed to create a file promise")})
				return
			}
			items = append(items, provider)
		}
		s.startDraggingItems(&r, items)
	})
}

func newMacFilePromise(file platform.FilePromise) id {
	delegate := autorelease(send(macFilePromiseClass(), "new"))
	macFilePromises.Store(delegate, file)
	provider := autorelease(send(send(class("NSFilePromiseProvider"), "alloc"),
		"initWithFileType:delegate:", uintptr(nsString("public.data")), uintptr(delegate)))
	// The provider's delegate property is weak. Finder can request
	// a write after the drag source has finished its gesture.
	send(provider, "setUserInfo:", uintptr(delegate))
	return provider
}

func writeMacFilePromise(self id, _ objc.SEL, _ id, url id, handler uintptr) {
	value, ok := macFilePromises.Load(self)
	if !ok {
		replyFilePromise(handler, os.ErrClosed)
		return
	}
	file := value.(platform.FilePromise)
	reply := blockCopy(handler)
	// Copy the path while AppKit owns the URL. The download can wait
	// on the network without pinning a thread to an autorelease pool.
	path := objc.Send[string](url, sel("fileSystemRepresentation"))
	retain(self) // keep this provider available until the asynchronous reply
	go func() {
		err := fulfillMacFilePromise(path, file)
		withPool(func() {
			defer release(self)
			defer blockRelease(reply)
			replyFilePromise(reply, err)
		})
	}()
}

func replyFilePromise(handler uintptr, err error) {
	var nativeErr id
	if err != nil {
		info := send(class("NSDictionary"), "dictionaryWithObject:forKey:",
			uintptr(nsString(err.Error())), uintptr(nsString("NSLocalizedDescription")))
		nativeErr = send(class("NSError"), "errorWithDomain:code:userInfo:",
			uintptr(nsString("dev.mygo.file-promise")), 1, uintptr(info))
	}
	callBlock(handler, uintptr(nativeErr))
}

func fulfillMacFilePromise(path string, file platform.FilePromise) error {
	// NSFilePromiseReceiver already coordinates the write. A second
	// coordinator can block until we call the completion handler.
	if !filepath.IsAbs(path) {
		return os.ErrInvalid
	}
	return file.WriteTo(path)
}
