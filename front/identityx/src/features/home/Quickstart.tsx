import {
  ArrowRight,
  Check,
  CircleCheck,
  Copy,
  Maximize,
  Minimize,
  PanelsTopLeft,
  Terminal,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { cn } from "@/shared/lib/utils";
import { Logo } from "./Brand";
import { action, contentWidth, iconButton } from "./styles";

const install = "npm i @trieoh/identityx-sdk-ts-react";
const snippet = `import { AuthProvider, ModernAuth } from
  "@trieoh/identityx-sdk-ts-react";

export function App() {
  return (
    <AuthProvider projectId="prj_demo">
      <ModernAuth initialView="signin" />
    </AuthProvider>
  );
}`;

function CopyButton({
  label,
  text,
  className,
}: {
  label: string;
  text: string;
  className?: string;
}) {
  const [status, setStatus] = useState("");
  useEffect(() => {
    if (!status) return;
    const timer = setTimeout(() => setStatus(""), 2200);
    return () => clearTimeout(timer);
  }, [status]);

  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setStatus("Copied");
    } catch {
      setStatus("Select and copy manually");
    }
  }

  return (
    <button
      type="button"
      className={cn(iconButton, "relative self-center", className)}
      onClick={copy}
      aria-label={`Copy ${label}`}
    >
      {status === "Copied" ? <Check size={17} /> : <Copy size={16} />}
      <span
        className="absolute right-full rounded-[5px] bg-card px-1.75 py-1 text-[13px] whitespace-nowrap text-foreground empty:hidden"
        role="status"
      >
        {status}
      </span>
    </button>
  );
}

function tokenColor(token: string) {
  if (token.startsWith('"')) return "text-[oklch(0.8_0.1_155)]";
  if (token === "App") return "text-[oklch(0.85_0.13_70)]";
  if (token === "ModernAuth" || token === "AuthProvider")
    return "text-[oklch(0.8_0.1_260)]";
  return "text-[oklch(0.78_0.12_300)]";
}

// Keep the copied example and the syntax-highlighted lines in sync.
function Example() {
  return (
    <pre
      className={cn(
        "my-4.5 self-center text-[12px] leading-[1.78] tracking-[-0.04em] wrap-anywhere whitespace-pre-wrap",
        "home-xs:text-[clamp(12px,3.05vw,16px)] home-xs:leading-[clamp(23px,3svh,29px)] home-xs:tracking-tight",
        "home-md:my-3 home-md:text-[clamp(13px,min(1.4vw,1.75svh),16px)] home-md:leading-[clamp(22px,3.1svh,33px)]",
      )}
    >
      <code className="font-mono">
        {snippet.split("\n").map((line, index) => (
          <span
            className={cn(
              "relative block pl-[2.65em]",
              "before:absolute before:left-0 before:w-[1.85em] before:text-right before:text-[0.87em] before:text-(--dim) before:content-[attr(data-line)]",
              "max-[361px]:px-1.5 max-[361px]:before:hidden",
              "home-md:pl-[clamp(45px,5vw,73px)] home-md:before:w-[calc(clamp(45px,5vw,73px)-1.6em)]",
            )}
            key={line}
            data-line={index + 1}
          >
            {line
              .split(
                /("[^"]*"|\b(?:AuthProvider|ModernAuth|App|import|from|export|function|return)\b)/,
              )
              .map((token, i) => {
                if (i % 2 === 0) return token;
                return (
                  <span className={tokenColor(token)} key={token}>
                    {token}
                  </span>
                );
              })}
            {"\n"}
          </span>
        ))}
      </code>
    </pre>
  );
}

// Both states share a grid cell so the form keeps its height on completion.
const loginState =
  "col-start-1 row-start-1 self-center inert:invisible motion-safe:[&:not([inert])]:animate-[ix-reveal_240ms_ease-out]";
const loginTitle =
  "mb-[clamp(14px,2svh,20px)] text-center font-heading text-2xl leading-[1.1] font-[560] tracking-[-0.055em]";

function LoginPreview() {
  const [method, setMethod] = useState<"email" | "GitHub" | "" | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    if (method !== null) heading.current?.focus({ preventScroll: true });
  }, [method]);

  return (
    <div
      className={cn(
        "ph-no-capture mx-auto my-4 grid w-9/10 max-w-85 grid-cols-1 self-center",
        "rounded-xl border border-input bg-card p-5 shadow-[0_12px_35px_#0003]",
        "home-sm:px-7 home-sm:py-[clamp(16px,2.75svh,28px)] home-md:w-[41%]",
      )}
    >
      <div className={cn(loginState, "text-center")} inert={!method}>
        <CircleCheck
          className="mx-auto mb-4.5 text-accent"
          size={32}
          aria-hidden
        />
        <h3 className={loginTitle} tabIndex={-1} ref={method ? heading : null}>
          Sign-in preview complete
        </h3>
        <p className="mt-3.5 mb-5.5 text-muted-foreground">
          You tried {method} sign-in. No account was created.
        </p>
        <button
          type="button"
          className={action({ size: "form" })}
          onClick={() => setMethod("")}
        >
          Try again
        </button>
      </div>
      <form
        className={loginState}
        inert={!!method}
        onSubmit={(event) => {
          event.preventDefault();
          event.currentTarget.reset();
          setMethod("email");
        }}
        autoComplete="off"
      >
        <h3 className={loginTitle} tabIndex={-1} ref={method ? null : heading}>
          Welcome back
        </h3>
        <button
          type="button"
          className={action({ size: "form", variant: "outline" })}
          onClick={() => setMethod("GitHub")}
        >
          <Logo name="GitHub" /> Continue with GitHub
        </button>
        <div
          className={cn(
            "my-[clamp(8px,1.45svh,14px)] flex items-center gap-3 text-xs/normal text-muted-foreground",
            "before:h-px before:flex-1 before:bg-border after:h-px after:flex-1 after:bg-border",
          )}
        >
          or
        </div>
        <label>
          Email address
          <input
            className="mt-1.5 mb-[clamp(12px,1.7svh,16px)] min-h-10.5 w-full rounded-md border border-input px-3.25 placeholder:text-(--dim)"
            type="email"
            placeholder="you@example.com"
            required
          />
        </label>
        <button type="submit" className={action({ size: "form" })}>
          Continue <ArrowRight size={16} aria-hidden />
        </button>
      </form>
    </div>
  );
}

const bar = "min-h-(--bar) gap-2.5 border-b border-border font-medium";
const switchButton =
  "flex items-center gap-2.5 border-b-2 border-transparent text-muted-foreground hover:text-accent aria-pressed:border-accent aria-pressed:text-white";
const pane =
  "col-start-1 row-start-2 grid min-w-0 max-[861px]:motion-safe:transition-opacity max-[861px]:motion-safe:duration-200 home-md:row-start-1";

export function Quickstart() {
  const [preview, setPreview] = useState(false);
  // Enable pane transitions only after the first explicit expand action.
  const [expanded, setExpanded] = useState<boolean | null>(null);
  return (
    <section
      className={cn(
        contentWidth,
        "ix-demo grid scroll-mt-6 grid-cols-1 overflow-hidden rounded-[14px] border border-[#ffffff35] bg-card text-sm/normal",
        "shadow-[0_0_0_7px_#ffffff08,0_20px_40px_#0003,0_6px_110px_#d5771010]",
        "max-[861px]:max-w-155 max-[861px]:grid-rows-[auto_1fr] max-[361px]:w-[calc(100%-28px)]",
        "home-md:min-h-[clamp(365px,47.5svh,500px)]",
      )}
      id="quickstart"
      aria-label="React quickstart"
      data-expanded={expanded}
    >
      <div
        className={cn(
          bar,
          "flex gap-3.75 bg-[#ffffff04] pr-1 pl-3.25 home-sm:gap-4.5 home-sm:pr-2.25 home-sm:pl-5.5 home-md:hidden",
        )}
        role="group"
        aria-label="Example view"
      >
        <button
          type="button"
          className={switchButton}
          aria-pressed={!preview}
          onClick={() => setPreview(false)}
        >
          <Logo className="text-[#9bbcff]" name="React" size={20} /> App.tsx
        </button>
        <button
          type="button"
          className={switchButton}
          aria-pressed={preview}
          onClick={() => setPreview(true)}
        >
          <PanelsTopLeft size={16} /> Preview
        </button>
        {!preview && (
          <CopyButton className="pr-2.5" label="App.tsx" text={snippet} />
        )}
      </div>
      <div
        data-slide="code"
        className={cn(
          pane,
          "grid-rows-[1fr_auto] bg-[oklch(0.16_0.012_260)] home-md:z-1 home-md:w-(--code-width) home-md:grid-rows-[auto_1fr_auto] home-md:border-r home-md:border-border",
          preview && "max-[861px]:invisible max-[861px]:opacity-0",
        )}
      >
        <div
          className={cn(
            bar,
            "hidden items-center bg-[#ffffff04] pr-2.25 pl-5.5 home-md:flex",
          )}
        >
          <span className="flex items-center gap-2.5 self-stretch border-b-2 border-accent px-1">
            <Logo className="text-[#9bbcff]" name="React" size={20} /> App.tsx
          </span>
          <CopyButton label="App.tsx" text={snippet} />
        </div>
        <Example />
        <div
          className={cn(
            "flex min-h-(--bar) items-center gap-1.5 border-t border-border pr-1 pl-3.25",
            "text-[clamp(11px,2.9vw,14px)] text-[#cccfd8]",
            "max-[361px]:pl-1.75 max-[361px]:tracking-[-0.03em]",
            "home-sm:gap-2.5 home-sm:pr-2.25 home-sm:pl-5.5 home-sm:text-sm/normal",
          )}
        >
          <Terminal
            className="shrink-0 text-accent max-[381px]:hidden"
            size={18}
            aria-hidden
          />
          <code className="font-mono wrap-anywhere">{install}</code>
          <CopyButton label="install command" text={install} />
        </div>
      </div>
      <div
        className={cn(
          pane,
          "grid-rows-1 bg-[radial-gradient(#ffffff19_1px,transparent_1px)] bg-size-[14px_14px] bg-center",
          "max-[861px]:min-h-[calc(clamp(230px,30svh,290px)+36px+var(--bar))] home-md:grid-rows-[auto_1fr]",
          !preview && "max-[861px]:invisible max-[861px]:opacity-0",
        )}
      >
        <div
          className={cn(
            bar,
            "relative hidden items-center bg-card home-md:flex",
          )}
        >
          <span
            data-slide="title"
            className="flex w-full items-center gap-2.5 self-stretch pr-1 pl-6.5"
          >
            <PanelsTopLeft size={17} /> Preview
          </span>
          <button
            type="button"
            className={cn(iconButton, "absolute right-2.25")}
            aria-label={expanded ? "Show code and preview" : "Expand preview"}
            onClick={() => setExpanded(!expanded)}
          >
            {expanded ? <Minimize size={16} /> : <Maximize size={16} />}
          </button>
        </div>
        <div data-slide="form" className="contents min-w-0 home-md:grid">
          <LoginPreview />
        </div>
      </div>
    </section>
  );
}
