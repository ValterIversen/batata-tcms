package files

import "errors"

var (
	// ErrTooLarge é devolvido quando o anexo passa de MaxSize.
	ErrTooLarge = errors.New("arquivo maior que o limite permitido")
	// ErrInvalidKey protege contra chaves manipuladas que tentam sair do
	// diretório de anexos.
	ErrInvalidKey = errors.New("chave de armazenamento inválida")
)
