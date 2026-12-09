import type { Purchase } from "@trieoh/univents-api/schemas";
import { formatMoney } from "@/shared/lib/money";
import type { CheckoutEvent } from "../api/checkout-event";
import type { PurchaseCatalog } from "../api/purchase-catalog";

export function paymentLabel(purchase: Purchase) {
  if (purchase.total_cents === 0) return "Gratuito";
  if (purchase.payment_method === "pix") return "Pix";
  if (purchase.payment_method === "credit_card") return "Cartão de crédito";
  return purchase.payment_method ?? "Não informada";
}

export async function downloadPurchaseReceipt(
  purchase: Purchase,
  catalog: PurchaseCatalog,
  event?: CheckoutEvent | null,
) {
  if (purchase.status !== "approved") return;

  const { jsPDF } = await import("jspdf");
  const pdf = new jsPDF({ unit: "mm", format: "a4" });
  const free = purchase.total_cents === 0;
  const title = free ? "Comprovante de pedido" : "Recibo de pagamento";
  const ink = "#15182E";
  const muted = "#51586D";
  const paper = "#F1F3F8";
  const left = 18;
  const right = 192;
  let y = 24;

  const font = (size: number, color = ink, bold = false) => {
    pdf.setFont("helvetica", bold ? "bold" : "normal");
    pdf.setFontSize(size);
    pdf.setTextColor(color);
  };
  const reserve = (height: number) => {
    if (y + height <= 272) return false;
    pdf.addPage();
    y = 24;
    return true;
  };
  const paragraph = (text: string, size = 11, color = ink, bold = false) => {
    font(size, color, bold);
    const lines: string[] = pdf.splitTextToSize(text, right - left);
    for (const line of lines) {
      reserve(6);
      pdf.text(line, left, y);
      y += size > 16 ? 10 : 6;
    }
  };
  const money = (cents: number) => formatMoney(cents, purchase.currency);

  pdf.setProperties({
    title,
    subject: `Pedido ${purchase.purchase_id}`,
    author: "Univents",
  });
  paragraph("UNIVENTS", 11, muted, true);
  y += 4;
  paragraph(title, 24, ink, true);
  if (event) paragraph(event.name, 13, ink, true);
  if (event?.editionName) paragraph(event.editionName, 10, muted);

  y += 5;
  paragraph(`Pedido: ${purchase.purchase_id}`, 10);
  if (purchase.created_at) {
    const date = new Date(purchase.created_at).toLocaleString("pt-BR", {
      dateStyle: "short",
      timeStyle: "short",
    });
    paragraph(`Pedido realizado em: ${date}`, 10);
  }
  paragraph(`Forma de pagamento: ${paymentLabel(purchase)}`, 10);

  const tableHeader = () => {
    pdf.setFillColor(paper);
    pdf.roundedRect(left, y, right - left, 9, 1.5, 1.5, "F");
    font(9, muted, true);
    pdf.text("Item", left + 3, y + 6);
    pdf.text("Qtd.", 113, y + 6, { align: "right" });
    pdf.text("Valor unitário", 150, y + 6, { align: "right" });
    pdf.text("Subtotal", right - 3, y + 6, { align: "right" });
    y += 10;
  };

  y += 6;
  reserve(22);
  tableHeader();
  for (const item of purchase.items) {
    const key = `${item.item_type}:${item.item_id}`;
    const fallback =
      item.item_type === "ticket"
        ? "Ingresso"
        : item.item_type === "product"
          ? "Produto"
          : "Atividade";
    font(10);
    const lines: string[] = pdf.splitTextToSize(
      catalog[key]?.name ?? fallback,
      80,
    );
    lines.forEach((line, index) => {
      if (reserve(13)) tableHeader();
      font(10);
      pdf.text(line, left + 3, y + 5);
      if (index === 0) {
        pdf.text(String(item.quantity), 113, y + 5, { align: "right" });
        pdf.text(money(item.unit_price_cents), 150, y + 5, { align: "right" });
        pdf.text(
          money(item.unit_price_cents * item.quantity),
          right - 3,
          y + 5,
          { align: "right" },
        );
      }
      y += 5;
    });
    y += 4;
    pdf.setDrawColor("#DADEEA");
    pdf.line(left, y, right, y);
    y += 1;
  }

  y += 5;
  reserve(20);
  pdf.setFillColor(ink);
  pdf.roundedRect(left, y, right - left, 16, 2, 2, "F");
  font(11, "#FFFFFF", true);
  pdf.text(free ? "Total do pedido" : "Total pago", left + 5, y + 10);
  font(16, "#FFFFFF", true);
  pdf.text(money(purchase.total_cents), right - 5, y + 10, { align: "right" });
  y += 24;
  if (event?.contactEmail)
    paragraph(`Contato do evento: ${event.contactEmail}`, 10, muted);

  const pageCount = pdf.getNumberOfPages();
  for (let page = 1; page <= pageCount; page++) {
    pdf.setPage(page);
    font(9, muted);
    pdf.text("Univents", left, 285);
    pdf.text(`${page} / ${pageCount}`, right, 285, { align: "right" });
  }
  pdf.save(`recibo-${purchase.purchase_id}.pdf`);
}
