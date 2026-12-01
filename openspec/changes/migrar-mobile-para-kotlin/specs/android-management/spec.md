## Purpose

Define as ferramentas de gestão do app Android para ADMIN e MANAGER: usuários, importação de planilha, ajustes de ponto e dias fora da jornada, respeitando as permissões aplicadas pela API.

## ADDED Requirements

### Requirement: Acesso por papel
O app SHALL mostrar as telas de gestão apenas para ADMIN e MANAGER e SHALL tratar como definitivas as respostas 403 da API, que é quem aplica as permissões.

#### Scenario: Usuário comum
- **WHEN** um usuário sem papel de gestão abre o app
- **THEN** o app não exibe as entradas de gestão

### Requirement: Gestão de usuários
O app SHALL listar, criar e editar usuários, atribuir gestor e desativar ou reativar contas, e SHALL mostrar a mensagem da API quando a regra de domínio impedir a operação.

#### Scenario: Desativar usuário
- **WHEN** um ADMIN desativa um usuário da própria árvore
- **THEN** o app envia a desativação e mostra o usuário como desativado

#### Scenario: Desativação negada
- **WHEN** a API recusa a desativação, por exemplo por haver equipe direta
- **THEN** o app mantém o usuário ativo e mostra o motivo recebido

### Requirement: Importação de planilha
O app SHALL permitir escolher um arquivo, enviá-lo à API e mostrar o resultado da importação, e SHALL permitir baixar os modelos de planilha.

#### Scenario: Importação com erros por linha
- **WHEN** a API informa que algumas linhas foram rejeitadas
- **THEN** o app mostra o resumo e os erros por linha

#### Scenario: Arquivo grande demais
- **WHEN** o arquivo escolhido excede o limite da API
- **THEN** o app mostra a mensagem de erro recebida

### Requirement: Ajustes de ponto de um usuário
O app SHALL permitir criar, editar e excluir registros de ponto de um usuário da equipe e recalcular os dias trabalhados, sempre pela API.

#### Scenario: Editar registro
- **WHEN** o gestor salva um registro com horários válidos
- **THEN** o app envia a alteração e mostra a lista atualizada

### Requirement: Dias fora da jornada
O app SHALL listar de forma paginada os dias trabalhados fora da escala de um usuário.

#### Scenario: Lista vazia
- **WHEN** o usuário não tem dias fora da jornada
- **THEN** o app mostra um estado vazio
