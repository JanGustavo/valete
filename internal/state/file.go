package state

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// stateFile é o formato serializado de .valete/state.json.
type stateFile struct {
	ProjectQASessions map[string]string `json:"project_qa_sessions,omitempty"`
	Tasks             []Task            `json:"tasks"`
}

// FileStore persiste o estado em .valete/state.json com escrita atômica
// (arquivo temporário + rename).
type FileStore struct {
	path string

	mu sync.Mutex
}

// NewFileStore cria um FileStore cujo estado fica em root/.valete/state.json.
func NewFileStore(root string) *FileStore {
	return &FileStore{path: filepath.Join(root, ".valete", "state.json")}
}

// Path devolve o caminho do arquivo de estado.
func (s *FileStore) Path() string { return s.path }

// List implementa Store.
func (s *FileStore) List(ctx context.Context) ([]Task, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("state: listar: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var tasks []Task
	err := s.withFileLock(func() error {
		data, err := s.read()
		if err != nil {
			return err
		}
		tasks = append([]Task(nil), data.Tasks...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

// Get implementa Store.
func (s *FileStore) Get(ctx context.Context, id string) (Task, error) {
	if err := ctx.Err(); err != nil {
		return Task{}, fmt.Errorf("state: obter: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var found Task
	err := s.withFileLock(func() error {
		data, err := s.read()
		if err != nil {
			return err
		}
		for _, task := range data.Tasks {
			if task.ID == id {
				found = task
				return nil
			}
		}
		return fmt.Errorf("state: obter %q: %w", id, ErrNotFound)
	})
	if err != nil {
		return Task{}, err
	}
	return found, nil
}

// Save implementa Store.
func (s *FileStore) Save(ctx context.Context, task Task) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("state: salvar: %w", err)
	}
	if task.ID == "" {
		return fmt.Errorf("state: salvar: id vazio")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.withFileLock(func() error {
		data, err := s.read()
		if err != nil {
			return err
		}

		replaced := false
		for i := range data.Tasks {
			if data.Tasks[i].ID == task.ID {
				data.Tasks[i] = task
				replaced = true
				break
			}
		}
		if !replaced {
			data.Tasks = append(data.Tasks, task)
		}
		return s.write(data)
	})
}

// GetProjectQASession implementa QASessionStore devolvendo a sessão macro de QA
// salva para agentName no projeto (ou "" se inexistente).
func (s *FileStore) GetProjectQASession(ctx context.Context, agentName string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("state: obter sessão qa do projeto: %w", err)
	}
	key := strings.TrimSpace(agentName)
	if key == "" {
		return "", nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var sessionID string
	err := s.withFileLock(func() error {
		data, err := s.read()
		if err != nil {
			return err
		}
		sessionID = data.ProjectQASessions[key]
		return nil
	})
	if err != nil {
		return "", err
	}
	return sessionID, nil
}

// SaveProjectQASession implementa QASessionStore gravando ou limpando (quando
// sessionID está vazio) a sessão contínua de QA associada a agentName.
func (s *FileStore) SaveProjectQASession(ctx context.Context, agentName, sessionID string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("state: salvar sessão qa do projeto: %w", err)
	}
	key := strings.TrimSpace(agentName)
	if key == "" {
		return fmt.Errorf("state: salvar sessão qa do projeto: agente vazio")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.withFileLock(func() error {
		data, err := s.read()
		if err != nil {
			return err
		}
		if strings.TrimSpace(sessionID) == "" {
			if len(data.ProjectQASessions) == 0 {
				return nil
			}
			delete(data.ProjectQASessions, key)
			return s.write(data)
		}
		if data.ProjectQASessions == nil {
			data.ProjectQASessions = make(map[string]string)
		}
		if data.ProjectQASessions[key] == sessionID {
			return nil
		}
		data.ProjectQASessions[key] = sessionID
		return s.write(data)
	})
}

// read devolve o estado gravado; arquivo ausente equivale a estado vazio.
func (s *FileStore) read() (stateFile, error) {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return stateFile{}, nil
	}
	if err != nil {
		return stateFile{}, fmt.Errorf("state: ler %s: %w", s.path, err)
	}

	var data stateFile
	if err := json.Unmarshal(raw, &data); err != nil {
		return stateFile{}, fmt.Errorf("state: decodificar %s: %w", s.path, err)
	}
	return data, nil
}

// write grava o estado atomicamente: temporário no mesmo diretório + rename.
func (s *FileStore) write(data stateFile) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("state: criar diretório %s: %w", dir, err)
	}

	raw, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("state: codificar estado: %w", err)
	}
	raw = append(raw, '\n')

	tmp, err := os.CreateTemp(dir, "state-*.tmp")
	if err != nil {
		return fmt.Errorf("state: criar temporário em %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("state: escrever temporário: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("state: sincronizar temporário: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("state: fechar temporário: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("state: renomear temporário: %w", err)
	}
	return nil
}
