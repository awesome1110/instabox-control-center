package winstore

import (
	"encoding/json"
	"fmt"
	"instabox.local/controlcenter/internal/core"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type Store struct {
	db, lock uintptr
	dll      *syscall.LazyDLL
	Dir      string
	DBPath   string
}

func Open() (*Store, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return nil, fmt.Errorf("LOCALAPPDATA missing")
	}
	dir := filepath.Join(base, "InstaBoxControlCenterGo")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	k := syscall.NewLazyDLL("kernel32.dll")
	name, _ := syscall.UTF16PtrFromString("Local\\InstaBoxControlCenterGoPreview")
	h, _, err := k.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return nil, fmt.Errorf("mutex failed")
	}
	if err == syscall.Errno(183) {
		k.NewProc("CloseHandle").Call(h)
		return nil, fmt.Errorf("Control Center is already running")
	}
	dbPath := filepath.Join(dir, "preview.sqlite3")
	dbInfo, dbStatErr := os.Stat(dbPath)
	existingDatabase := dbStatErr == nil && dbInfo.Size() > 0
	s := &Store{lock: h, Dir: dir, DBPath: dbPath, dll: syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "winsqlite3.dll"))}
	if err := s.dll.Load(); err != nil {
		s.Close()
		return nil, fmt.Errorf("Windows SQLite unavailable")
	}
	path, _ := syscall.UTF16PtrFromString(dbPath)
	r, _, _ := s.dll.NewProc("sqlite3_open16").Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&s.db)))
	runtime.KeepAlive(path)
	if r != 0 {
		s.Close()
		return nil, fmt.Errorf("SQLite open failed (%d)", r)
	}
	if err := s.exec("PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=3000; CREATE TABLE IF NOT EXISTS app_state (id INTEGER PRIMARY KEY CHECK(id=1), payload BLOB NOT NULL);"); err != nil {
		s.Close()
		return nil, err
	}
	// Preserve the working v0.7 database before the first v0.8 state write.
	// This is a one-time online SQLite backup; it never copies API keys because
	// credentials are stored separately in Windows Credential Manager.
	marker := filepath.Join(dir, "v0.8.0-first-run-backup.done")
	if existingDatabase {
		if _, markerErr := os.Stat(marker); os.IsNotExist(markerErr) {
			backupPath := filepath.Join(dir, "pre-v0.8.0-"+time.Now().Format("20060102-150405")+".sqlite3")
			if err := s.Backup(backupPath); err != nil {
				s.Close()
				return nil, fmt.Errorf("could not create automatic pre-v0.8.0 database backup: %w", err)
			}
			if err := os.WriteFile(marker, []byte(backupPath+"\n"), 0600); err != nil {
				s.Close()
				return nil, fmt.Errorf("database backup created at %s but backup marker could not be saved: %w", backupPath, err)
			}
		}
	}
	return s, nil
}
func (s *Store) exec(q string) error {
	b, _ := syscall.BytePtrFromString(q)
	r, _, _ := s.dll.NewProc("sqlite3_exec").Call(s.db, uintptr(unsafe.Pointer(b)), 0, 0, 0)
	runtime.KeepAlive(b)
	if r != 0 {
		return fmt.Errorf("SQLite exec failed (%d)", r)
	}
	return nil
}
func (s *Store) prepare(q string) (uintptr, error) {
	b, _ := syscall.BytePtrFromString(q)
	var stmt uintptr
	r, _, _ := s.dll.NewProc("sqlite3_prepare_v2").Call(s.db, uintptr(unsafe.Pointer(b)), ^uintptr(0), uintptr(unsafe.Pointer(&stmt)), 0)
	runtime.KeepAlive(b)
	if r != 0 {
		return 0, fmt.Errorf("SQLite prepare failed (%d)", r)
	}
	return stmt, nil
}
func (s *Store) Load() (core.State, error) {
	var v core.State
	st, err := s.prepare("SELECT payload FROM app_state WHERE id=1")
	if err != nil {
		return v, err
	}
	defer s.dll.NewProc("sqlite3_finalize").Call(st)
	r, _, _ := s.dll.NewProc("sqlite3_step").Call(st)
	if r == 101 {
		return v, nil
	}
	if r != 100 {
		return v, fmt.Errorf("SQLite read failed (%d)", r)
	}
	n, _, _ := s.dll.NewProc("sqlite3_column_bytes").Call(st, 0)
	p, _, _ := s.dll.NewProc("sqlite3_column_blob").Call(st, 0)
	if p == 0 || n > 256<<20 {
		return v, fmt.Errorf("invalid state blob")
	}
	err = json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(p)), int(n)), &v)
	return v, err
}
func (s *Store) Save(v core.State) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	st, err := s.prepare("INSERT OR REPLACE INTO app_state(id,payload) VALUES(1,?)")
	if err != nil {
		return err
	}
	defer s.dll.NewProc("sqlite3_finalize").Call(st)
	r, _, _ := s.dll.NewProc("sqlite3_bind_blob").Call(st, 1, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), ^uintptr(0))
	runtime.KeepAlive(b)
	if r != 0 {
		return fmt.Errorf("SQLite bind failed (%d)", r)
	}
	r, _, _ = s.dll.NewProc("sqlite3_step").Call(st)
	if r != 101 {
		return fmt.Errorf("SQLite write failed (%d)", r)
	}
	return nil
}
func (s *Store) Close() error {
	if s.db != 0 {
		s.dll.NewProc("sqlite3_close").Call(s.db)
		s.db = 0
	}
	if s.lock != 0 {
		syscall.NewLazyDLL("kernel32.dll").NewProc("CloseHandle").Call(s.lock)
		s.lock = 0
	}
	return nil
}

// Backup writes a transactionally consistent copy using SQLite's online backup API.
func (s *Store) Backup(path string) error {
	if s.db == 0 {
		return fmt.Errorf("database is closed")
	}
	destPath, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var dest uintptr
	r, _, _ := s.dll.NewProc("sqlite3_open16").Call(uintptr(unsafe.Pointer(destPath)), uintptr(unsafe.Pointer(&dest)))
	runtime.KeepAlive(destPath)
	if r != 0 {
		return fmt.Errorf("backup database could not be opened (%d)", r)
	}
	defer s.dll.NewProc("sqlite3_close").Call(dest)
	mainName, _ := syscall.BytePtrFromString("main")
	backup, _, _ := s.dll.NewProc("sqlite3_backup_init").Call(dest, uintptr(unsafe.Pointer(mainName)), s.db, uintptr(unsafe.Pointer(mainName)))
	runtime.KeepAlive(mainName)
	if backup == 0 {
		return fmt.Errorf("SQLite backup initialization failed")
	}
	step := s.dll.NewProc("sqlite3_backup_step")
	result := uintptr(0)
	for i := 0; i < 100; i++ {
		result, _, _ = step.Call(backup, ^uintptr(0))
		if result == 101 {
			break
		} // SQLITE_DONE
		if result != 0 && result != 5 && result != 6 {
			break
		} // OK, BUSY, LOCKED
		if result == 5 || result == 6 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	finish, _, _ := s.dll.NewProc("sqlite3_backup_finish").Call(backup)
	if result != 101 {
		return fmt.Errorf("SQLite backup did not complete (step=%d, finish=%d)", result, finish)
	}
	if finish != 0 {
		return fmt.Errorf("SQLite backup finish failed (%d)", finish)
	}
	return nil
}

// VerifyBackup runs SQLite quick_check and validates the serialized application
// state without restoring or changing the active database.
func (s *Store) VerifyBackup(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	live, err := filepath.Abs(s.DBPath)
	if err != nil {
		return err
	}
	if strings.EqualFold(filepath.Clean(abs), filepath.Clean(live)) {
		return fmt.Errorf("cannot verify the active database as a backup")
	}
	info, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < 100 {
		return fmt.Errorf("backup is not a regular SQLite database file")
	}
	path16, err := syscall.UTF16PtrFromString(abs)
	if err != nil {
		return err
	}
	var db uintptr
	openResult, _, _ := s.dll.NewProc("sqlite3_open16").Call(uintptr(unsafe.Pointer(path16)), uintptr(unsafe.Pointer(&db)))
	runtime.KeepAlive(path16)
	if openResult != 0 {
		if db != 0 {
			s.dll.NewProc("sqlite3_close").Call(db)
		}
		return fmt.Errorf("backup database could not be opened (%d)", openResult)
	}
	defer s.dll.NewProc("sqlite3_close").Call(db)
	queryOnly, _ := syscall.BytePtrFromString("PRAGMA query_only=ON")
	var queryStmt uintptr
	prep, _, _ := s.dll.NewProc("sqlite3_prepare_v2").Call(db, uintptr(unsafe.Pointer(queryOnly)), ^uintptr(0), uintptr(unsafe.Pointer(&queryStmt)), 0)
	runtime.KeepAlive(queryOnly)
	if prep != 0 {
		return fmt.Errorf("could not enforce read-only backup verification (%d)", prep)
	}
	step, _, _ := s.dll.NewProc("sqlite3_step").Call(queryStmt)
	s.dll.NewProc("sqlite3_finalize").Call(queryStmt)
	if step != 101 {
		return fmt.Errorf("could not enable read-only backup verification (%d)", step)
	}

	quickCheck, _ := syscall.BytePtrFromString("PRAGMA quick_check")
	var checkStmt uintptr
	prep, _, _ = s.dll.NewProc("sqlite3_prepare_v2").Call(db, uintptr(unsafe.Pointer(quickCheck)), ^uintptr(0), uintptr(unsafe.Pointer(&checkStmt)), 0)
	runtime.KeepAlive(quickCheck)
	if prep != 0 {
		return fmt.Errorf("SQLite integrity check could not be prepared (%d)", prep)
	}
	checkRows := 0
	for {
		step, _, _ = s.dll.NewProc("sqlite3_step").Call(checkStmt)
		if step == 101 { // SQLITE_DONE
			break
		}
		if step != 100 { // SQLITE_ROW
			s.dll.NewProc("sqlite3_finalize").Call(checkStmt)
			return fmt.Errorf("SQLite integrity check failed (%d)", step)
		}
		textPtr, _, _ := s.dll.NewProc("sqlite3_column_text").Call(checkStmt, 0)
		textLen, _, _ := s.dll.NewProc("sqlite3_column_bytes").Call(checkStmt, 0)
		if textPtr == 0 || textLen == 0 || textLen > 4096 {
			s.dll.NewProc("sqlite3_finalize").Call(checkStmt)
			return fmt.Errorf("SQLite integrity check returned an invalid result")
		}
		value := string(unsafe.Slice((*byte)(unsafe.Pointer(textPtr)), int(textLen)))
		if !strings.EqualFold(strings.TrimSpace(value), "ok") {
			s.dll.NewProc("sqlite3_finalize").Call(checkStmt)
			return fmt.Errorf("SQLite integrity check reported: %s", value)
		}
		checkRows++
	}
	s.dll.NewProc("sqlite3_finalize").Call(checkStmt)
	if checkRows == 0 {
		return fmt.Errorf("SQLite integrity check returned no result")
	}

	query, _ := syscall.BytePtrFromString("SELECT payload FROM app_state WHERE id=1")
	var stmt uintptr
	prep, _, _ = s.dll.NewProc("sqlite3_prepare_v2").Call(db, uintptr(unsafe.Pointer(query)), ^uintptr(0), uintptr(unsafe.Pointer(&stmt)), 0)
	runtime.KeepAlive(query)
	if prep != 0 {
		return fmt.Errorf("backup does not contain a compatible app_state table (%d)", prep)
	}
	defer s.dll.NewProc("sqlite3_finalize").Call(stmt)
	step, _, _ = s.dll.NewProc("sqlite3_step").Call(stmt)
	if step != 100 {
		return fmt.Errorf("backup contains no application state payload (%d)", step)
	}
	n, _, _ := s.dll.NewProc("sqlite3_column_bytes").Call(stmt, 0)
	blob, _, _ := s.dll.NewProc("sqlite3_column_blob").Call(stmt, 0)
	if blob == 0 || n == 0 || n > 256<<20 {
		return fmt.Errorf("backup state payload is empty or too large")
	}
	var state core.State
	if err := json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(blob)), int(n)), &state); err != nil {
		return fmt.Errorf("backup state payload is invalid: %w", err)
	}
	if state.Poll < 5 || state.Poll > 120 {
		return fmt.Errorf("backup contains an unsupported polling interval")
	}
	if err := core.ValidateProductState(state); err != nil {
		return fmt.Errorf("backup application state is invalid: %w", err)
	}
	return nil
}

// Restore replaces the active SQLite database from a validated backup and returns its state payload.
func (s *Store) Restore(path string) (core.State, error) {
	var state core.State
	if s.db == 0 {
		return state, fmt.Errorf("database is closed")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return state, err
	}
	live, err := filepath.Abs(s.DBPath)
	if err != nil {
		return state, err
	}
	if strings.EqualFold(filepath.Clean(abs), filepath.Clean(live)) {
		return state, fmt.Errorf("cannot restore the active database file onto itself")
	}
	srcPath, err := syscall.UTF16PtrFromString(abs)
	if err != nil {
		return state, err
	}
	var src uintptr
	openResult, _, _ := s.dll.NewProc("sqlite3_open16").Call(uintptr(unsafe.Pointer(srcPath)), uintptr(unsafe.Pointer(&src)))
	runtime.KeepAlive(srcPath)
	if openResult != 0 {
		if src != 0 {
			s.dll.NewProc("sqlite3_close").Call(src)
		}
		return state, fmt.Errorf("backup database could not be opened (%d)", openResult)
	}
	defer s.dll.NewProc("sqlite3_close").Call(src)
	query, _ := syscall.BytePtrFromString("SELECT payload FROM app_state WHERE id=1")
	var stmt uintptr
	prep, _, _ := s.dll.NewProc("sqlite3_prepare_v2").Call(src, uintptr(unsafe.Pointer(query)), ^uintptr(0), uintptr(unsafe.Pointer(&stmt)), 0)
	runtime.KeepAlive(query)
	if prep != 0 {
		return state, fmt.Errorf("backup does not contain a compatible app_state table (%d)", prep)
	}
	defer func() {
		if stmt != 0 {
			s.dll.NewProc("sqlite3_finalize").Call(stmt)
		}
	}()
	step, _, _ := s.dll.NewProc("sqlite3_step").Call(stmt)
	if step != 100 {
		return state, fmt.Errorf("backup contains no application state payload (%d)", step)
	}
	n, _, _ := s.dll.NewProc("sqlite3_column_bytes").Call(stmt, 0)
	blob, _, _ := s.dll.NewProc("sqlite3_column_blob").Call(stmt, 0)
	if blob == 0 || n == 0 || n > 256<<20 {
		return state, fmt.Errorf("backup state payload is empty or too large")
	}
	if err = json.Unmarshal(unsafe.Slice((*byte)(unsafe.Pointer(blob)), int(n)), &state); err != nil {
		return state, fmt.Errorf("backup state payload is invalid: %w", err)
	}
	if state.Poll < 5 || state.Poll > 120 {
		return state, fmt.Errorf("backup contains an unsupported polling interval")
	}
	if err := core.ValidateProductState(state); err != nil {
		return state, fmt.Errorf("backup application state is invalid: %w", err)
	}
	s.dll.NewProc("sqlite3_finalize").Call(stmt)
	stmt = 0
	mainName, _ := syscall.BytePtrFromString("main")
	backup, _, _ := s.dll.NewProc("sqlite3_backup_init").Call(s.db, uintptr(unsafe.Pointer(mainName)), src, uintptr(unsafe.Pointer(mainName)))
	runtime.KeepAlive(mainName)
	if backup == 0 {
		return state, fmt.Errorf("SQLite restore initialization failed")
	}
	stepProc := s.dll.NewProc("sqlite3_backup_step")
	result := uintptr(0)
	for i := 0; i < 100; i++ {
		result, _, _ = stepProc.Call(backup, ^uintptr(0))
		if result == 101 {
			break
		}
		if result != 0 && result != 5 && result != 6 {
			break
		}
		if result == 5 || result == 6 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	finish, _, _ := s.dll.NewProc("sqlite3_backup_finish").Call(backup)
	if result != 101 {
		return state, fmt.Errorf("SQLite restore did not complete (step=%d, finish=%d)", result, finish)
	}
	if finish != 0 {
		return state, fmt.Errorf("SQLite restore finish failed (%d)", finish)
	}
	return state, nil
}
