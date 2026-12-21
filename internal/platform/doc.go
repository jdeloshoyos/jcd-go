// Package platform isolates operating-system specific behaviour: attribute
// extraction, drive enumeration, canonical path spelling, opening files with
// the default handler, starting helper programs (Explorer, a terminal, an
// editor) without a shell, and the clipboard.
//
// This is the only package in the project that carries build-tagged,
// OS-specific code. Everything else is portable.
package platform
