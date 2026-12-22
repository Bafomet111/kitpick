package main

/*
#cgo LDFLAGS: -lsqlite3
#include <sqlite3.h>
#include <stdlib.h>
#include <unistd.h>
static int bind_text(sqlite3_stmt *s, int i, const char *v) {
    return sqlite3_bind_text(s, i, v, -1, SQLITE_TRANSIENT);
}
*/
import "C"
import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"
)

type database struct{ conn *C.sqlite3 }

func (d *database) close() { C.sqlite3_close(d.conn) }

func (d *database) failure() error {
	return fmt.Errorf("SQLite · %s", C.GoString(C.sqlite3_errmsg(d.conn)))
}

func openDB(path string) (*database, error) {
	return connectDB(path, false)
}

func connectDB(path string, readonly bool) (*database, error) {
	if readonly && !exists(path) {
		path = ":memory:"
		readonly = false
	}
	flags := C.int(C.SQLITE_OPEN_READWRITE | C.SQLITE_OPEN_CREATE)
	if readonly {
		flags = C.SQLITE_OPEN_READONLY
	}
	d := new(database)
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	if C.sqlite3_open_v2(p, &d.conn, flags, nil) != C.SQLITE_OK {
		e := d.failure()
		d.close()
		return nil, e
	}
	C.sqlite3_busy_timeout(d.conn, 5000)
	if readonly {
		return d, nil
	}
	for _, table := range []string{
		"apps(name TEXT PRIMARY KEY, source TEXT, hash TEXT)",
		"events(time TEXT DEFAULT CURRENT_TIMESTAMP, action TEXT, name TEXT)",
		"packages(name TEXT PRIMARY KEY, kind TEXT)",
		"origins(name TEXT PRIMARY KEY, ref TEXT, origin TEXT)",
		"scripts(project TEXT, executable TEXT PRIMARY KEY)",
	} {
		if e := d.exec("CREATE TABLE IF NOT EXISTS " + table); e != nil {
			d.close()
			return nil, e
		}
	}
	return d, nil
}

// Each statement owns its bindings and is finalized before control returns to the CLI.
func (d *database) query(sql string, args ...string) ([][]string, error) {
	var stmt *C.sqlite3_stmt
	q := C.CString(sql)
	defer C.free(unsafe.Pointer(q))
	if C.sqlite3_prepare_v2(d.conn, q, -1, &stmt, nil) != C.SQLITE_OK {
		return nil, d.failure()
	}
	defer C.sqlite3_finalize(stmt)
	if int(C.sqlite3_bind_parameter_count(stmt)) != len(args) {
		return nil, errors.New(tr("SQLite · incorrect parameter count", "SQLite · неверное число параметров"))
	}
	for i, v := range args {
		if strings.ContainsRune(v, 0) {
			return nil, errors.New(tr("invalid parameter", "недопустимый параметр"))
		}
		p := C.CString(v)
		rc := C.bind_text(stmt, C.int(i+1), p)
		C.free(unsafe.Pointer(p))
		if rc != C.SQLITE_OK {
			return nil, d.failure()
		}
	}
	var rows [][]string
	for {
		switch C.sqlite3_step(stmt) {
		case C.SQLITE_DONE:
			return rows, nil
		case C.SQLITE_ROW:
			row := make([]string, int(C.sqlite3_column_count(stmt)))
			for i := range row {
				p := C.sqlite3_column_text(stmt, C.int(i))
				if p != nil {
					row[i] = C.GoStringN((*C.char)(unsafe.Pointer(p)), C.sqlite3_column_bytes(stmt, C.int(i)))
				}
			}
			rows = append(rows, row)
		default:
			return nil, d.failure()
		}
	}
}

func (d *database) exec(sql string, args ...string) error {
	_, err := d.query(sql, args...)
	return err
}

func (d *database) record(action, name string, changes ...[]string) error {
	if err := d.exec("BEGIN IMMEDIATE"); err != nil {
		return err
	}
	defer func() {
		if C.sqlite3_get_autocommit(d.conn) == 0 {
			d.exec("ROLLBACK")
		}
	}()
	for _, s := range changes {
		if err := d.exec(s[0], s[1:]...); err != nil {
			return err
		}
	}
	if err := d.exec("INSERT INTO events(action,name) VALUES(?,?)", action, name); err != nil {
		return err
	}
	return d.exec("COMMIT")
}

func terminal(f *os.File) bool { return C.isatty(C.int(f.Fd())) == 1 }
