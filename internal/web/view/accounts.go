package view

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/valteriversen/batata-tcms/internal/domain"
	"github.com/valteriversen/batata-tcms/internal/files"
)

func accountURL(projectID, accountID int64) string {
	return projectURL(projectID, "accounts", idString(accountID))
}

// accountFormFor devolve o formulário com erro, se for o desta conta, ou os
// dados gravados dela.
func accountFormFor(data AccountsData, accountID int64) Form {
	if data.EditingID == accountID && len(data.Form.Errors) > 0 {
		return data.Form
	}
	for _, account := range data.Accounts {
		if account.ID == accountID {
			return FormFrom(map[string]string{
				"name": account.Name, "login": account.Login, "password": account.Password,
				"environment": account.Environment, "notes": account.Notes,
			})
		}
	}
	return NewForm()
}

// maxUpload é o limite de um envio, conferido também no navegador.
func maxUpload() string { return strconv.Itoa(files.MaxSize) }

// fileExtension resume o arquivo que não dá para mostrar, como "csv".
func fileExtension(filename string) string {
	if ext := strings.TrimPrefix(filepath.Ext(filename), "."); ext != "" && len(ext) <= 5 {
		return ext
	}
	return "…"
}

// hasTestData diz se o caso tem dados ou contas para mostrar.
func hasTestData(version domain.CaseVersion) bool {
	return version.TestData != "" || len(version.Accounts) > 0
}

// nextBuild sugere a versão da execução mais recente, que quase sempre é a que
// vai ser testada de novo.
func nextBuild(data RunDetailData) string {
	if len(data.Executions) > 0 {
		return data.Executions[0].Build
	}
	return data.Run.Build
}
