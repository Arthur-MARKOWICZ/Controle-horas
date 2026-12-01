const translations = {
  'Invalid email or password': 'E-mail ou senha inválidos.',
  'Authentication is required': 'É necessário entrar para continuar.',
  'Access token is invalid or expired': 'Sua sessão expirou. Entre novamente.',
  'Refresh token is invalid or expired': 'Sua sessão expirou. Entre novamente.',
  'Biometric credentials are invalid': 'A credencial biométrica não é mais válida. Entre com sua senha e ative-a novamente.',
  'You do not have permission to perform this operation': 'Você não tem permissão para realizar esta operação.',
  'The operation conflicts with existing data.': 'A operação conflita com dados já existentes.',
  'Account is deactivated': 'Esta conta foi desativada. Fale com o administrador.',
  'Reassign this user team before deactivating': 'Reatribua a equipe deste usuário antes de desativá-lo.',
  'You cannot deactivate your own account': 'Você não pode desativar a própria conta.',
  'Assigned manager is deactivated': 'O responsável escolhido está desativado.',
}

function translate(message) { return translations[message] || message }

export function errorMessage(error, fallback = 'Não foi possível concluir a operação.') {
  const message = error?.response?.data?.message || error?.message
  if (message === 'Network Error') return 'Não foi possível conectar ao servidor.'
  return message ? translate(message) : fallback
}
