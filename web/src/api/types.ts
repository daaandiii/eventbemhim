import type { components } from "@/api/schema";

type S = components["schemas"];

export type Problem = S["Problem"];
export type Me = S["Me"];
export type User = S["User"];
export type Consent = S["Consent"];
export type EventSummary = S["EventSummary"];
export type EventDetail = S["Event"];
export type ViewerState = S["ViewerState"];
export type Journey = S["Journey"];
export type JourneyCode = Journey["code"];
export type JourneyFlag = Journey["flags"][number];
export type NextAction = S["NextAction"];
export type EventRef = S["EventRef"];
export type Payment = S["Payment"];
export type PaymentChannel = S["PaymentChannel"];
export type Ticket = S["Ticket"];
export type TicketQr = S["TicketQr"];
export type Certificate = S["Certificate"];
export type CertificateVerification = S["CertificateVerification"];
export type Registration = S["Registration"];
export type RegistrationCreate = S["RegistrationCreate"];
export type ActivityItem = S["ActivityItem"];
export type TokenResponse = S["TokenResponse"];
export type Pagination = S["Pagination"];
