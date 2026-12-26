import { useState } from 'react';
import { toast } from 'sonner';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import * as z from 'zod';
import { ArrowRight, Check, Loader2 } from 'lucide-react';
import { useAuth } from "../../AuthProvider";
import FormInput from './Shared/FormInput';
import FormError from './Shared/FormError';
import { Button } from './Shared/Button';

const signUpSchema = z.object({
  email: z.email("E-mail inválido"),
  password: z.string().min(8, "A senha deve ter pelo menos 8 caracteres"),
  confirmPassword: z.string(),
}).refine((data) => data.password === data.confirmPassword, {
  message: "As senhas não coincidem",
  path: ["confirmPassword"],
});

type SignUpFormValues = z.infer<typeof signUpSchema>;

export interface SignUpLegalDocument {
  document: "terms" | "privacy_policy";
  version: string;
  label: string;
  url?: string;
  language?: string;
}

export interface ModernSignUpProps {
  legalDocuments?: SignUpLegalDocument[];
  onVersionOutdated?: () => Promise<void> | void;
  onSuccess?: (message?: string) => Promise<void>;
  onFailed?: (message: string, trace?: string[]) => Promise<void>;
  signInRedirect?: () => void;
}

export function ModernSignUp({
  legalDocuments = [],
  onVersionOutdated,
  onSuccess,
  onFailed,
  signInRedirect,
}: ModernSignUpProps) {
  const [isLoading, setIsLoading] = useState(false);
  const [accepted, setAccepted] = useState<Record<string, boolean>>({});
  const [legalError, setLegalError] = useState("");
  const { auth } = useAuth();

  const {
    register,
    handleSubmit,
    formState: { errors },
  } = useForm<SignUpFormValues>({
    resolver: zodResolver(signUpSchema),
    defaultValues: { email: '', password: '', confirmPassword: '' },
  });

  const onSubmit = async (data: SignUpFormValues) => {
    const missing = legalDocuments.find((d) => !accepted[d.document + ":" + d.version]);
    if (missing) {
      setLegalError(`Aceite ${missing.label} para continuar.`);
      return;
    }
    setLegalError("");
    setIsLoading(true);
    try {
      const payload = legalDocuments.length
        ? legalDocuments.map((d) => ({
            document: d.document,
            version: d.version,
            accepted: Boolean(accepted[d.document + ":" + d.version]),
            ...(d.language ? { language: d.language } : {}),
          }))
        : undefined;
      const response = await auth.register(data.email, data.password, payload);
      if (response.success) {
        if (onSuccess) await onSuccess(response.message);
        else {
          toast.success("Conta criada com sucesso!");
          if (signInRedirect) signInRedirect();
        }
      } else {
        if (response.error_id === "legal-version-outdated" || response.error_id === "legal-acceptance-required") {
          setAccepted({});
          await onVersionOutdated?.();
          setLegalError("Uma nova versão dos documentos legais foi publicada. Revise e aceite novamente.");
        }
        if (onFailed) await onFailed(response.message, response.trace);
        else toast.error(response.message || 'Erro ao criar conta');
      }
    } catch {
      toast.error('Ocorreu um erro inesperado');
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <form
      onSubmit={handleSubmit(onSubmit)}
      className="space-y-4"
    >
      <div className="space-y-1">
        <FormInput
          label="E-mail"
          type="email"
          autoComplete="email"
          error={!!errors.email}
          {...register('email')}
        />
        <FormError message={errors.email?.message} />
      </div>

      <div className="space-y-1">
        <FormInput
          label="Senha"
          type="password"
          autoComplete="new-password"
          error={!!errors.password}
          {...register('password')}
        />
        <FormError message={errors.password?.message} />
      </div>

      <div className="space-y-1">
        <FormInput
          label="Confirmar Senha"
          type="password"
          autoComplete="new-password"
          error={!!errors.confirmPassword}
          {...register('confirmPassword')}
        />
        <FormError message={errors.confirmPassword?.message} />
      </div>

      {legalDocuments.length > 0 && (
        <div>
          {legalDocuments.map((doc) => (
            <label
              key={doc.document}
              className="flex min-h-9 cursor-pointer items-center gap-3 text-[13px] leading-5 text-muted-foreground pointer-coarse:min-h-11"
            >
              <input
                type="checkbox"
                checked={Boolean(accepted[doc.document + ":" + doc.version])}
                onChange={(e) => {
                  setAccepted((prev) => ({
                    ...prev,
                    [doc.document + ":" + doc.version]: e.target.checked,
                  }));
                  setLegalError("");
                }}
                className="peer sr-only"
              />
              <span
                aria-hidden="true"
                className="grid size-5 shrink-0 place-items-center rounded-[5px] border-[1.5px] border-muted-foreground bg-background text-transparent transition-colors peer-checked:border-primary peer-checked:bg-primary peer-checked:text-primary-foreground peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary"
              >
                <Check className="size-3.5" strokeWidth={3} />
              </span>
              <span className="min-w-0">
                Li e aceito:{" "}
                {doc.url ? (
                  <a
                    href={doc.url}
                    target="_blank"
                    rel="noreferrer"
                    className="font-medium text-foreground underline underline-offset-4"
                  >
                    {doc.label}
                  </a>
                ) : (
                  <strong className="font-medium text-foreground">{doc.label}</strong>
                )}{" "}
                <span className="text-xs whitespace-nowrap tabular-nums">
                  v{doc.version}
                </span>
              </span>
            </label>
          ))}
          <FormError message={legalError} />
        </div>
      )}

      <Button
        type="submit"
        disabled={isLoading}
        className="w-full flex items-center justify-center gap-2"
      >
        {isLoading ? <Loader2 className="w-5 h-5 animate-spin" /> : (
          <>
            Criar Conta
            <ArrowRight className="w-4 h-4" />
          </>
        )}
      </Button>
    </form>
  );
}
