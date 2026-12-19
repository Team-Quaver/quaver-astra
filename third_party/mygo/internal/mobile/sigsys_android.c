// The pidfd system calls, which Android's seccomp filter forbids before
// Android 12, answer ENOSYS here instead of killing the app.
//
// Go asks the kernel for pidfd_open the first time a program starts or
// finds a process (os.checkPidfd), and Android before 12 forbids it:
// seccomp sends SIGSYS. An executable's runtime ignores that SIGSYS
// (golang/go#69065), but the app is a shared library, whose runtime
// leaves SIGSYS to the host, and debuggerd's handler kills the app: an
// Android 10 TV crashed at start. Here the call fails as an old kernel's
// would, with ENOSYS, and Go waits for processes without pidfds. Any
// other SIGSYS still goes to debuggerd.

#include <errno.h>
#include <signal.h>
#include <string.h>
#include <sys/syscall.h>
#include <ucontext.h>

static struct sigaction old_sigsys;

static void on_sigsys(int sig, siginfo_t *info, void *ctx) {
	if (info->si_code == SYS_SECCOMP &&
		(info->si_syscall == __NR_pidfd_open || info->si_syscall == __NR_pidfd_send_signal ||
		 info->si_syscall == __NR_pidfd_getfd)) {
		// The kernel skipped the call: its result is the return register.
		ucontext_t *uc = ctx;
#if defined(__aarch64__)
		uc->uc_mcontext.regs[0] = (unsigned long)-ENOSYS;
		return;
#elif defined(__arm__)
		uc->uc_mcontext.arm_r0 = (unsigned long)-ENOSYS;
		return;
#elif defined(__x86_64__)
		uc->uc_mcontext.gregs[REG_RAX] = -ENOSYS;
		return;
#elif defined(__i386__)
		uc->uc_mcontext.gregs[REG_EAX] = -ENOSYS;
		return;
#endif
	}
	if (old_sigsys.sa_flags & SA_SIGINFO) {
		if (old_sigsys.sa_sigaction != NULL) {
			old_sigsys.sa_sigaction(sig, info, ctx);
			return;
		}
	} else if (old_sigsys.sa_handler != SIG_DFL && old_sigsys.sa_handler != SIG_IGN) {
		old_sigsys.sa_handler(sig);
		return;
	}
	signal(SIGSYS, SIG_DFL);
	raise(SIGSYS);
}

__attribute__((constructor)) static void handle_sigsys(void) {
	struct sigaction sa;
	memset(&sa, 0, sizeof sa);
	sa.sa_sigaction = on_sigsys;
	// On the signal stack, which Go's threads have and cgo asks for.
	sa.sa_flags = SA_SIGINFO | SA_ONSTACK | SA_RESTART;
	sigemptyset(&sa.sa_mask);
	sigaction(SIGSYS, &sa, &old_sigsys);
}
