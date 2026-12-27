package domain

import "time"

// Organization é o registro único de configuração da instalação.
type Organization struct {
	Name           string
	HasLogo        bool
	LogoMime       string
	ColorPrimary   string
	ColorSecondary string
	ColorAccent    string
	DefaultLocale  string
	// RequireTwoFactor exige a confirmação em duas etapas de todas as contas.
	RequireTwoFactor bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type User struct {
	ID                 int64
	Email              string
	Name               string
	IsRoot             bool
	MustChangePassword bool
	Locale             string
	Theme              string
	Active             bool
	// TwoFactor diz que a pessoa ligou a confirmação em duas etapas.
	TwoFactor bool
	CreatedAt time.Time
	UpdatedAt time.Time

	// Via é o nome do token quando o usuário age pela API. Fica registrado no
	// que ele criar, para separar o trabalho do pipeline ou da IA do trabalho
	// feito à mão.
	Via string
}

type Project struct {
	ID          int64
	Key         string
	Name        string
	Description string
	Archived    bool
	ArchivedAt  time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ProjectMembership é um projeto acompanhado do que o usuário pode fazer nele.
type ProjectMembership struct {
	Project Project
	Access  Access
}

// Member é a participação de um usuário em um projeto, com os dados do usuário
// já carregados para exibição.
type Member struct {
	UserID     int64
	UserName   string
	UserEmail  string
	UserActive bool
	Profile    Profile
	CreatedAt  time.Time
}
