import { interactionUsage } from "./interaction-usage";
import { dashboardUsage } from "./dashboard-usage";
import { collectionUsage } from "./collection-usage";
import type { Values } from "../catalog";

export function usage(name: string, v: Values): string {
  const interaction = interactionUsage(name, v);
  if (interaction !== undefined) return interaction;
  const dashboard = dashboardUsage(name,v);
  if (dashboard !== undefined) return dashboard;
  const collection = collectionUsage(name, v);
  if (collection !== undefined) return collection;
  let imports = name;
  let setup = "";
  let jsx = "";
  const prop = (key: string, customName?: string) => {
    const val = v[key];
    const attr = customName ?? key;
    if (val === undefined || val === "") return "";
    if (typeof val === "boolean") return val ? attr : "";
    return `${attr}="${val}"`;
  };
  const q = (key: string) => JSON.stringify(v[key]);
  const state = (initial: string, varName = "value") =>
    `const [${varName}, set${varName[0].toUpperCase()}${varName.slice(1)}] = createSignal(${initial});\\n\\n`;
  switch (name) {
    case "Sidebar":
      jsx = `<Sidebar currentId="overview" sections={[{ title: "Menu", items: [{ id: "overview", label: "Visão Geral" }] }]} />`;
      break;
    case "CatalogNav":
      jsx = `<CatalogNav\\n  activeId="button"\\n  top={{ id: "all", label: "Todos os componentes", href: "#/" }}\\n  sections={[{ id: "actions", title: "Ações", href: "#/group/acoes", items: [{ id: "button", label: "Button", href: "#/components/Button" }] }]}\\n/>`;
      break;
    case "Breadcrumb":
      jsx = `<Breadcrumb items={[{ label: "Início", href: "#/" }, { label: "Componentes" }, { label: "Breadcrumb", current: true }]} />`;
      break;
    case "Loading":
      jsx = `<Loading ${prop("size")} ${prop("tone")} ${prop("layout")} ${prop("showLabel")} label={${q("label")}} />`;
      break;
    case "Avatar":
      jsx = `<Avatar name={${q("name")}} initials={${q("initials")}} src={${q("src")}} ${prop("size")} />`;
      break;
    case "Badge":
      jsx = `<Badge ${prop("variant")}>${v.content}</Badge>`;
      break;
    case "Switch":
      setup = state(String(v.checked), "checked");
      jsx = `<Switch aria-label="Receber notificações" checked={checked()} onChange={setChecked} ${prop("disabled")} />`;
      break;
    case "Checkbox":
      setup = state(String(v.checked), "checked");
      jsx = `<Checkbox checked={checked()} onChange={setChecked} label={${q("label")}} description={${q("description")}} ${prop("indeterminate")} />`;
      break;
    case "SearchInput":
      setup = state(q("value") ?? '""');
      jsx = `<SearchInput value={value()} onInput={e => setValue(e.currentTarget.value)} ${prop("placeholder")} ${prop("loading")} />`;
      break;
    case "Card":
      jsx = `<Card ${prop("variant")}>\\n  <h3 class="text-base font-semibold">${v.title}</h3>\\n  <p class="text-sm text-muted-foreground">${v.content}</p>\\n</Card>`;
      break;
    case "Link":
      jsx = `<Link href="#/">{${q("children")}}</Link>`;
      break;
    case "CodeBlock":
      imports += ", Toaster";
      jsx = `<Toaster position="bottom-right" />\\n<CodeBlock code={${q("code")}} />`;
      break;
    case "Button":
      jsx = `<Button ${prop("variant")} ${prop("size")} ${prop("disabled")}\\n  aria-label={${q("children")}}\\n  onClick={() => console.log("Ação executada")}\\n>\\n  ${v.size === "icon" ? '<IconArrowUpRight class="size-4" />' : `{${q("children")}}`}\\n</Button>`;
      break;
    case "Input":
    case "Textarea": {
      setup = state(q("value") ?? '""');
      const extras =
        name === "Textarea"
          ? [
              v.autosize ? "autosize" : "",
              v.autosize && Number(v.maxRows) ? `maxRows={${Number(v.maxRows)}}` : "",
              v.showCount ? "showCount" : "",
              Number(v.maxlength) > 0 ? `maxlength={${Number(v.maxlength)}}` : "",
              v.resize && v.resize !== (v.autosize ? "none" : "vertical") ? prop("resize") : "",
            ]
              .filter(Boolean)
              .join(" ")
          : "";
      jsx = `<${name} aria-label="${name === "Input" ? "E-mail" : "Descrição"}"\\n  ${prop("placeholder")} ${prop("disabled")} ${extras}\\n  value={value()} onInput={event => setValue(event.currentTarget.value)}\\n/>`;
      break;
    }
    case "InputLabel":
      setup = state(q("value") ?? '""');
      jsx = `<InputLabel label={${q("label")}} ${prop("variant")} ${prop("placeholder")} ${prop("disabled")} ${prop("required")}\n  value={value()} onInput={event => setValue(event.currentTarget.value)}\n/>`;
      break;
    case "Label":
      imports += ", Input";
      jsx = `<Label for={${q("for")}}>{${q("children")}}</Label>\\n<Input id={${q("for")}} />`;
      break;
    case "Field":
      imports += ", Input";
      jsx = `<Field label={${q("label")}} description={${q("description")}} error={${q("error")}} for="field-demo">\\n  <Input id="field-demo" placeholder="Digite aqui..." />\\n</Field>`;
      break;
    case "Combobox":
      setup = state(q("value"));
      jsx = `<Combobox value={value()} onChange={setValue} options={[{ value: "1", label: "Opção 1" }, { value: "2", label: "Opção 2" }]} ${prop("placeholder")} ${prop("variant")} ${v.variant === "underline" ? prop("label") : ""} />`;
      break;
    case "Tabs": {
      const panel = (text: string) => (v.panels ? `, content: <p>${text}</p>` : "");
      jsx = `<Tabs ariaLabel="Seções" defaultValue="overview" ${prop("variant")} ${prop("size")} ${prop("orientation")} ${prop("activation")} ${prop("fullWidth")} ${v.panels ? prop("keepMounted") : ""}\\n  items={[\\n    { id: "overview", label: "Visão geral"${panel("Resumo do projeto.")} },\\n    { id: "activity", label: "Atividade", count: ${Number(v.count)}${panel("Últimas alterações.")} },\\n    { id: "settings", label: "Ajustes"${panel("Preferências.")} },\\n  ]}\\n/>`;
      break;
    }
    case "Separator":
      jsx = `<Separator ${prop("orientation")} ${prop("variant")} ${v.label ? `label={${q("label")}}` : ""} ${v.label ? prop("labelPosition") : ""} ${v.decorative ? "" : "decorative={false}"} />`;
      break;
    case "Accordion":
      jsx = `<Accordion items={[{ id: "1", title: "Primeiro item", content: "Conteúdo do item." }, { id: "2", title: "Segundo item", content: "Outro conteúdo." }]} />`;
      break;
    case "Dialog":
    case "AlertModal":
    case "Drawer":
    case "MultiStepDialog":
      setup = state("false", "open");
      imports += ", Button";
      jsx = `<Button onClick={() => setOpen(true)}>Abrir ${name}</Button>\\n\\n<${name} open={open()} onOpenChange={setOpen} title={${q("title")}}>\\n  <p>Conteúdo do painel.</p>\\n</${name}>`;
      break;
    case "Tooltip":
      imports += ", Button";
      jsx = `<Tooltip content={${q("content")}}>\\n  <Button variant="outline">Passe o mouse</Button>\\n</Tooltip>`;
      break;
    case "Toaster":
      imports = "toast, Button";
      jsx = `<Button onClick={() => toast.success("Ação realizada com sucesso!")}>Disparar Toast</Button>`;
      break;
    case "StatusDot":
      jsx = `<StatusDot ${prop("tone")} label={${q("label")}} ${prop("size")} />`;
      break;
    case "Callout":
      jsx = `<Callout ${prop("tone")} title={${q("title")}}>\\n  <p>${v.children}</p>\\n</Callout>`;
      break;
    case "Meter":
      jsx = `<Meter\\n  value={${v.value}}\\n  max={100}\\n  label={${q("label")}}\\n  valueLabel="${v.value}%"\\n  ${prop("tone")}${v.showMarkers ? `\\n  markers={[\\n    { value: 50, label: "Ritmo esperado" },\\n    { value: 90, label: "Limite", tone: "destructive" },\\n  ]}` : ""}\\n/>`;
      break;
    case "CopyButton":
      jsx = `<CopyButton text={${q("text")}} ${prop("size")} />`;
      break;
    case "ToggleGroup":
      setup = state(q("value"));
      jsx = `<ToggleGroup\\n  ariaLabel="Filtrar por serviço"\\n  value={value()}\\n  onChange={setValue}\\n  ${prop("size")}\\n  items={[\\n    { value: "all", label: "Todos" },\\n    { value: "identityx", label: "IdentityX" },\\n  ]}\\n/>`;
      break;
    case "PageHeader":
      jsx = `<PageHeader title={${q("title")}} description={${q("description")}} />`;
      break;
    case "PageSection":
      jsx = `<PageSection title={${q("title")}} aside={${q("aside")}}>\\n  <p>Conteúdo da seção.</p>\\n</PageSection>`;
      break;
    case "Table":
      jsx = `<Table\\n  caption="Serviços"\\n  ${prop("density")}\\n  items={services}\\n  columns={[\\n    { id: "name", header: "Serviço", cell: (row) => row.name },\\n    { id: "p95", header: "p95", align: "right", cell: (row) => \`\${row.p95} ms\` },\\n  ]}\\n/>`;
      break;
    case "EmptyState":
      jsx = `<EmptyState title={${q("title")}} description={${q("description")}} />`;
      break;
    case "Skeleton":
      jsx = `<Skeleton ${prop("width")} ${prop("height")} />`;
      break;
    case "CardSkeleton":
      jsx = `<CardSkeleton lines={${Number(v.lines)}} hasImage={${Boolean(v.hasImage)}} />`;
      break;
    case "MultiStepStepper":
      setup = state(q("currentStep"), "currentStep");
      jsx = `<MultiStepStepper steps={[{ id: "1", title: "Conta", description: "Dados de acesso" }, { id: "2", title: "Perfil", description: "Informações públicas" }]} currentStep={currentStep()} onStepClick={setCurrentStep} />`;
      break;
    case "MultiStepFields":
      imports += ", createSignal";
      setup = `const [data, setData] = createSignal({ name: "", bio: "" });\\n\\n`;
      jsx = `<MultiStepFields values={data()} onChange={(key, val) => setData(prev => ({ ...prev, [key]: val }))} fields={[{ kind: "text", name: "name", label: "Nome" }, { kind: "textarea", name: "bio", label: "Biografia" }]} />`;
      break;
    case "MultiStepSummaryCard":
      jsx = `<MultiStepSummaryCard summary={{\\n  title: ${q("title")}, badge: ${q("badge")}, items: [{ label: "Projeto", value: ${q("value")}, mono: ${q("mono")}, fullWidth: ${q("fullWidth")} }],\\n}} />`;
      break;
    case "VirtualizedContainer":
      setup = `const items = Array.from({ length: ${Number(String(v.count).replaceAll(".", ""))} }, (_, index) => index + 1);\\n\\n`;
      jsx = `<VirtualizedContainer items={items} columns={${Number(v.columns)}} estimatedRowHeight={72} gap={8} overscan={${Number(v.overscan)}}>\\n  {item => <div class="rounded-md border p-4">Item {item}</div>}\\n</VirtualizedContainer>`;
      break;
    case "OverlayScrollbar":
      jsx = v.enabled
        ? "<OverlayScrollbar />"
        : "<Show when={enabled()}>\\n  <OverlayScrollbar />\\n</Show>";
      jsx +=
        '\\n<main>\\n  <For each={Array.from({ length: 30 }, (_, i) => i + 1)}>\\n    {n => <p class="p-8">Conteúdo {n}</p>}\\n  </For>\\n</main>';
      if (!v.enabled) setup = state("false", "enabled");
      break;
    case "Spinner":
      jsx = `<Spinner size={${q("size")}} activeColor="var(--primary)" trackColor="var(--accent)" />`;
      break;
    case "DesktopOnly":
      jsx = `<DesktopOnly\\n  threshold={${Number(v.threshold) || 1200}}\\n  title={${q("title")}}\\n  description={${q("description")}}\\n  actionLabel={${q("actionLabel")}}\\n>\\n  <div class="p-6 border border-border rounded-xl bg-card text-center">\\n    <p class="text-sm font-medium">Conteúdo visível apenas em telas desktop.</p>\\n  </div>\\n</DesktopOnly>`;
      break;
    case "CanvasControls":
      setup = state("1", "scale");
      jsx = `<div class="relative h-44 w-full rounded-xl border border-border bg-muted/20 flex items-center justify-center overflow-hidden">\\n  <div style={{ transform: \`scale(\${scale()})\` }} class="px-4 py-2 bg-card border border-border rounded-lg shadow-sm text-xs font-medium">\\n    Elemento no Canvas\\n  </div>\\n  <CanvasControls\\n    scale={scale()}\\n    onZoomIn={() => setScale(s => Math.min(s + 0.1, 2))}\\n    onZoomOut={() => setScale(s => Math.max(s - 0.1, 0.2))}\\n    onReset={() => setScale(1)}\\n  />\\n</div>`;
      break;
    case "WaveText":
      jsx = `<WaveText\\n  text={${q("text")}}\\n  duration={${Number(v.duration) || 1400}}\\n  delay={${Number(v.delay) || 500}}\\n  lift={${Number(v.lift) || 12}}\\n  waveWidth={${Number(v.waveWidth) || 20}}\\n/>`;
      break;
    case "WaveSpinnerLoading":
      jsx = `<WaveSpinnerLoading\\n  text={${q("text")}}\\n  spinnerSize={${q("spinnerSize")}}\\n/>`;
      break;
    case "Reveal": {
      const stagger = Number(v.stagger) > 0;
      jsx = `<Reveal ${[
        prop("variant"),
        v.variant === "slide" ? prop("direction") : "",
        Number(v.distance) !== 15 && v.variant === "slide" ? `distance={${Number(v.distance)}}` : "",
        Number(v.duration) !== 0.4 ? `duration={${Number(v.duration)}}` : "",
        Number(v.delay) ? `delay={${Number(v.delay)}}` : "",
        stagger ? `stagger={${Number(v.stagger)}}` : "",
        v.once ? "" : "once={false}",
      ]
        .filter(Boolean)
        .join(" ")}>\\n  ${stagger ? "<Card>Primeiro item</Card>\\n  <Card>Segundo item</Card>\\n  <Card>Terceiro item</Card>" : "<Card>Conteúdo animado</Card>"}\\n</Reveal>`;
      imports += ", Card";
      break;
    }
    default:
      throw new Error(`Missing example for ${name}`);
  }
  if (name === "AlertModal" && v.loading)
    jsx = jsx.replace(
      "<AlertModal",
      '<AlertModal children={<Button variant="outline" onClick={() => setOpen(false)}>Encerrar simulação</Button>}',
    );
  if (name === "Drawer")
    jsx = jsx.replace(
      "<p>Conteúdo do painel.</p>",
      `<p>{${q("description")}}</p>`,
    );
  const extraProps: Record<string, string[]> = {
    Checkbox: [
      "position",
      "alignment",
      "size",
      "variant",
      "controlShape",
      "indeterminate",
      "required",
      "name",
      "value",
    ],
    SearchInput: ["disabled", "readonly", "required", "name"],
    Button: ["type", "title", "name", "value"],
    Input: [
      "type",
      "required",
      "readonly",
      "name",
      "min",
      "max",
      "step",
      "minlength",
      "maxlength",
      "autocomplete",
      "inputmode",
    ],
    Textarea: ["variant", "required", "readonly", "rows", "name"],
    Field: ["required", "name"],
    Combobox: ["disabled", "searchPlaceholder", "emptyMessage"],
    CodeBlock: ["filename", "showLineNumbers", "format"],
    Dialog: ["description", "closable", "preventClose"],
    AlertModal: ["loading", "confirmLabel", "cancelLabel"],
    MultiStepDialog: [
      "size",
      "description",
      "loading",
      "fixedHeight",
      "nextLabel",
      "submitLabel",
    ],
    Tooltip: ["placement", "align"],
    MultiStepStepper: ["orientation", "showDescriptions", "ariaLabel"],
    CatalogNav: ["mode"],
    DesktopOnly: ["threshold", "title", "description", "actionLabel"],
    CanvasControls: ["scale"],
    WaveText: ["text", "duration", "delay", "lift", "waveWidth"],
    WaveSpinnerLoading: ["text", "spinnerSize"],
    Spinner: ["size"],
    Card: ["href", "external"],
    EmptyState: ["variant"],
    Drawer: ["side"],
  };
  if (
    [
      "Button",
      "Input",
      "Textarea",
      "Checkbox",
      "Combobox",
      "Field",
      "SearchInput",
    ].includes(name)
  )
    extraProps[name] = [...(extraProps[name] ?? []), "id"];
  const keys = [...(extraProps[name] ?? []), ...(v.shape ? ["shape"] : [])];
  if (keys.length) {
    const attributes = keys
      .filter(
        (key) =>
          v[key] !== undefined &&
          !(
            ["id", "min", "max", "step", "minlength", "maxlength"].includes(
              key,
            ) && v[key] === ""
          ),
      )
      .map((key) => prop(key))
      .filter(Boolean)
      .join(" ");
    if (attributes) {
      const isSelfClosing = jsx.includes("/>");
      const insertAt = isSelfClosing ? jsx.indexOf("/>") : jsx.indexOf(">");
      jsx = `${jsx.slice(0, insertAt)} ${attributes}${jsx.slice(insertAt)}`;
    }
  }
  const cleanSetup = setup ? `${setup.trim()}\\n\\n` : "";
  const code = `import { ${imports} } from "@trieoh/ui-solid";\\n\\n${cleanSetup}${jsx}`;
  return code.replace(/\\n/g, "\n");
}

export const getComponentUsage = usage;
