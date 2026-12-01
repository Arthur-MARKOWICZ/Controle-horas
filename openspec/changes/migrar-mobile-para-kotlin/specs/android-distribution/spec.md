## Purpose

Define como o app Android é construído, verificado e publicado na Play Store, e como o app Expo antigo é aposentado.

## ADDED Requirements

### Requirement: Build assinado reproduzível
O projeto SHALL gerar um Android App Bundle assinado por comando documentado, com o keystore de assinatura fora do repositório e sem segredos versionados.

#### Scenario: Build de release
- **WHEN** o comando de release documentado é executado com as variáveis de assinatura
- **THEN** é gerado um AAB assinado com `versionCode` maior que o anterior

### Requirement: Somente HTTPS
O app SHALL se comunicar com a API apenas por HTTPS e SHALL NOT permitir tráfego em texto claro em builds de release.

#### Scenario: Endereço HTTP
- **WHEN** o build de release é configurado com URL `http://`
- **THEN** o build falha ou a requisição é bloqueada

### Requirement: Verificação contínua
O CI SHALL compilar o app, rodar a análise estática e os testes unitários a cada push e pull request que altere `android/`.

#### Scenario: Teste quebrado
- **WHEN** um teste unitário do app falha
- **THEN** o job de CI Android falha

### Requirement: Publicação na Play Store
O app SHALL ser publicado por faixa de teste interno antes da produção, com ficha da loja, política de privacidade e declaração de segurança de dados preenchidas.

#### Scenario: Teste interno
- **WHEN** um AAB assinado é enviado à faixa de teste interno
- **THEN** testadores convidados conseguem instalar e fazer login

### Requirement: Aposentadoria do app Expo
O repositório SHALL remover `mobile/`, o Expo Web e as referências a eles somente depois de o app Android atingir paridade com as telas listadas na proposta.

#### Scenario: Paridade atingida
- **WHEN** todas as telas do app Android estão verificadas contra o fluxo equivalente do app Expo
- **THEN** `mobile/` e suas referências em CI, documentação e hooks são removidos
