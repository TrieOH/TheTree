import { Button } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import type { CheckoutPayment } from "@/features/purchases/model/checkout";
import { PaymentFormSheet } from "./checkout/PaymentFormSheet";
import { PaymentMethodSelector } from "./checkout/PaymentMethodSelector";
import type { PaymentMethodI } from "./checkout/PaymentMethodSelector";
import { MercadoPagoForm } from "./MercadoPago";

interface Props {
  provider?: "mercadopago";
  amount: number;
  handleSubmit: (data: CheckoutPayment) => void;
  sellerPublicKey: string;
  beforeSelect?: () => boolean;
  disabled?: boolean;
}

export function PaymentProviderSelector(props: Props) {
  const isTooLowForCreditCard = () => props.amount < 100;
  const [method, setMethod] = createSignal<PaymentMethodI | null>(null);
  const [sheetOpen, setSheetOpen] = createSignal(false);
  const [formReady, setFormReady] = createSignal(false);

  const openPayment = () => {
    if (!method() || props.disabled || props.beforeSelect?.() === false) return;
    setSheetOpen(true);
  };

  const handleClose = () => {
    setSheetOpen(false);
    setFormReady(false);
  };

  return (
    <>
      <PaymentMethodSelector
        disabled={props.disabled}
        amountCents={props.amount}
        selectedMethod={method()}
        onSelectMethod={setMethod}
        isTooLowForCreditCard={isTooLowForCreditCard()}
      />

      <Button
        class="mt-3 h-10 w-full"
        disabled={!method() || props.disabled}
        onClick={openPayment}
      >
        {props.disabled
          ? "Processando…"
          : method() === "pix"
            ? "Pagar com Pix"
            : method() === "credit_card"
              ? "Continuar com cartão"
              : "Escolha como pagar"}
      </Button>

      <PaymentFormSheet
        open={sheetOpen()}
        method={method()}
        onClose={handleClose}
        onReady={() => setFormReady(true)}
      >
        {method() && formReady() && (
          <MercadoPagoForm
            amount={props.amount}
            method={method()!}
            handleSubmit={(data) => {
              props.handleSubmit(data);
              handleClose();
            }}
            sellerPublicKey={props.sellerPublicKey}
          />
        )}
      </PaymentFormSheet>
    </>
  );
}
