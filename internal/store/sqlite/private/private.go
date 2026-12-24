// Package private makes files and folders that only the server's own account
// can use, and holds the few file operations whose rules differ on Windows.
//
// On Unix each function is the os call of the same name: the mode decides who
// has access. Windows ignores a mode, so there the same calls write a
// protected access list (nothing is inherited from the folder above) that
// admits the running account, SYSTEM and Administrators, who can take any file
// anyway, as root can.
package private
