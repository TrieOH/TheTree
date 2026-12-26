import type { LegalLocale } from "../lib/legal-documents";

const en = {
  requestFailed: "Request failed. Try again.",
  signOut: "Sign out",
  backToSignIn: "Back to sign in",
  download: "Download my data",
  closeAccount: "Close account",
  data: {
    title: "Your data",
    description: "Download a copy of what we keep about you.",
    action: "Download",
  },
  usage: {
    title: "Usage analytics",
    on: "After sign-in, usage analytics uses your account ID without your email.",
    off: "Off in this browser.",
  },
  closing: {
    title: "Close your account?",
    summary: "You have 30 days to change your mind.",
    action: "Close",
    description:
      "You will be signed out everywhere. Sign in within 30 days to get your account back. After that, it is erased for good.",
    restricted:
      "Your account is erased for good after 30 days. Download your data first if you want a copy.",
    withProjects:
      "Your personal projects close with your account. Type their names to confirm.",
    cancel: "Cancel",
    projects: "Project names",
    projectsHint: "One per line, exactly as they are written.",
    projectsMissing: "Type the name of each project.",
    projectsMismatch: "These names don't match all of your personal projects.",
  },
  blocked: {
    reason: "Reason",
    contact: "Appeals and data requests",
  },
  document: {
    loading: "Loading document…",
    failed: "Could not load the document",
    failedHint: "Check your connection and try again.",
    retry: "Try again",
    unpublished: "Not published yet",
    version: "Version",
    read: "Read document",
    accept: "Accept",
    accepting: "Accepting…",
    accepted: "Documents accepted.",
    acceptFailed: "Could not record acceptance. Please try again.",
  },
  notice: {
    label: "Pending legal documents",
    title: "Updated legal documents",
    before: "Accept by",
    review: "Review",
    reviewTitle: "Review the updated documents",
    reviewDescription: "Read each document before you accept it.",
  },
  overdue: {
    title: "Acceptance required to continue",
    description:
      "The deadline to accept the updated documents has passed. Accept them to use your account again.",
    reload: "Reload documents",
  },
};

const pt: typeof en = {
  requestFailed: "Não foi possível concluir. Tente novamente.",
  signOut: "Sair",
  backToSignIn: "Voltar ao login",
  download: "Baixar meus dados",
  closeAccount: "Encerrar conta",
  data: {
    title: "Seus dados",
    description: "Baixe uma cópia do que guardamos sobre você.",
    action: "Baixar",
  },
  usage: {
    title: "Análise de uso",
    on: "Após o login, usamos o ID da conta para analisar o uso, sem enviar seu e-mail.",
    off: "Desativada neste navegador.",
  },
  closing: {
    title: "Encerrar sua conta?",
    summary: "Você tem 30 dias para voltar atrás.",
    action: "Encerrar",
    description:
      "Você sairá de todos os dispositivos. Entre em até 30 dias para recuperar a conta. Depois disso, ela é apagada de vez.",
    restricted:
      "Sua conta é apagada de vez depois de 30 dias. Baixe seus dados antes se quiser uma cópia.",
    withProjects:
      "Seus projetos pessoais fecham junto com a conta. Escreva os nomes deles para confirmar.",
    cancel: "Cancelar",
    projects: "Nomes dos projetos",
    projectsHint: "Um por linha, exatamente como estão escritos.",
    projectsMissing: "Escreva o nome de cada projeto.",
    projectsMismatch: "Os nomes não batem com todos os seus projetos pessoais.",
  },
  blocked: {
    reason: "Motivo",
    contact: "Contestação e pedidos sobre seus dados",
  },
  document: {
    loading: "Carregando documento…",
    failed: "Não foi possível carregar o documento",
    failedHint: "Confira sua conexão e tente novamente.",
    retry: "Tentar novamente",
    unpublished: "Documento ainda não publicado",
    version: "Versão",
    read: "Ler documento",
    accept: "Aceitar",
    accepting: "Aceitando…",
    accepted: "Documentos aceitos.",
    acceptFailed: "Não foi possível registrar o aceite. Tente novamente.",
  },
  notice: {
    label: "Documentos legais pendentes",
    title: "Documentos legais atualizados",
    before: "Aceite até",
    review: "Revisar",
    reviewTitle: "Revise os documentos atualizados",
    reviewDescription: "Leia cada documento antes de aceitar.",
  },
  overdue: {
    title: "Aceite necessário para continuar",
    description:
      "O prazo para aceitar os documentos atualizados passou. Aceite para voltar a usar sua conta.",
    reload: "Recarregar documentos",
  },
};

/** What the account screens say. */
export const accountText = (locale: LegalLocale) => (locale === "pt" ? pt : en);

/** The same language, as the SDK and `Intl` name it. */
export const fullLocale = (locale: LegalLocale) =>
  locale === "pt" ? "pt-BR" : "en";
