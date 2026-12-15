//go:build darwin && cgo

package proc

/*
#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <spawn.h>
#include <stdlib.h>
#include <sys/types.h>

// responsibility_spawnattrs_setdisclaim (libSystem, macOS 10.14 on) has
// the child answer for itself to TCC; looked up, as it has no header.
static int magpie_spawn_own(const char *path, char *const argv[], char *const envp[], const char *dir, int out, pid_t *pid) {
	posix_spawnattr_t attr;
	posix_spawn_file_actions_t fa;
	int err = posix_spawnattr_init(&attr);
	if (err != 0) return err;
	err = posix_spawn_file_actions_init(&fa);
	if (err != 0) { posix_spawnattr_destroy(&attr); return err; }
	sigset_t none, all;
	sigemptyset(&none);
	sigfillset(&all);
	posix_spawnattr_setsigmask(&attr, &none);
	posix_spawnattr_setsigdefault(&attr, &all);
	// only stdin, stdout and stderr are passed on, none of magpie's own
	posix_spawnattr_setflags(&attr, POSIX_SPAWN_CLOEXEC_DEFAULT | POSIX_SPAWN_SETSIGMASK | POSIX_SPAWN_SETSIGDEF);
	int (*disclaim)(posix_spawnattr_t *, int) = (int (*)(posix_spawnattr_t *, int))dlsym(RTLD_DEFAULT, "responsibility_spawnattrs_setdisclaim");
	if (disclaim != NULL) disclaim(&attr, 1);
	posix_spawn_file_actions_addopen(&fa, 0, "/dev/null", O_RDONLY, 0);
	posix_spawn_file_actions_adddup2(&fa, out, 1);
	posix_spawn_file_actions_adddup2(&fa, out, 2);
	if (dir != NULL) posix_spawn_file_actions_addchdir_np(&fa, dir);
	err = posix_spawn(pid, path, &fa, &attr, argv, envp);
	posix_spawn_file_actions_destroy(&fa);
	posix_spawnattr_destroy(&attr);
	return err;
}

static int magpie_responsible(pid_t pid) {
	pid_t (*f)(pid_t) = (pid_t (*)(pid_t))dlsym(RTLD_DEFAULT, "responsibility_get_pid_responsible_for_pid");
	if (f == NULL) return 0;
	pid_t r = f(pid);
	return r > 0 ? (int)r : 0;
}
*/
import "C"

// Responsible is the process macOS holds responsible for pid, the one its
// privacy prompts name; 0 when that can't be told.
func Responsible(pid int) int { return int(C.magpie_responsible(C.pid_t(pid))) }
