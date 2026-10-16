import type {
  ActivityItem,
  Certificate,
  EventDetail,
  Me,
  Payment,
  PaymentChannel,
  Registration,
  Ticket,
} from "@/api/types";

/**
 * Data contoh sintetis untuk MSW (dev & tes). Semua nama dan email fiktif; slug berawalan
 * "demo-" sehingga UI menampilkan chip "Data contoh".
 */

const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

export function iso(offsetMs: number, base = Date.now()): string {
  return new Date(base + offsetMs).toISOString();
}

export const DEMO_PASSWORD = "rahasia-contoh-123"; // gitleaks:allow sandi mock MSW (bukan sandi asli)

export function makeMe(): Me {
  return {
    id: "00000000-0000-4000-8000-000000000001",
    email: "peserta.contoh@example.com",
    full_name: "Rani Peserta Contoh",
    npm: "2210010001",
    role: "participant",
    email_verified: true,
    has_password: true,
    google_linked: false,
    is_demo: true,
    created_at: iso(-30 * DAY),
    is_admin: false,
    memberships: [],
    consents: [
      {
        purpose: "privacy_notice",
        status: "granted",
        notice_version: "1.0",
        granted_at: iso(-30 * DAY),
        withdrawn_at: null,
      },
      {
        purpose: "promotion",
        status: "granted",
        notice_version: "1.0",
        granted_at: iso(-30 * DAY),
        withdrawn_at: null,
      },
    ],
  };
}

const orgBem = {
  id: "10000000-0000-4000-8000-000000000001",
  slug: "demo-bem",
  name: "BEM UNIPI (contoh)",
};
const orgHima = {
  id: "10000000-0000-4000-8000-000000000002",
  slug: "demo-hima-si",
  name: "HIMA Sistem Informasi (contoh)",
};

type EventSeed = Omit<EventDetail, "viewer">;

function event(partial: Partial<EventSeed> & Pick<EventSeed, "id" | "slug" | "title">): EventSeed {
  return {
    org: orgBem,
    summary: null,
    description: null,
    venue: "Aula Kampus UNIPI",
    status: "published",
    starts_at: iso(7 * DAY),
    ends_at: iso(7 * DAY + 3 * HOUR),
    timezone: "Asia/Jakarta",
    registration_opens_at: iso(-3 * DAY),
    registration_closes_at: iso(6 * DAY),
    capacity: 120,
    seats_taken: 78,
    seats_available: 42,
    price_idr: 25000,
    is_free: false,
    cert_title: "Sertifikat Peserta",
    requires_npm: false,
    allow_minors: false,
    version: 1,
    ...partial,
  };
}

export function makeEvents(): EventSeed[] {
  return [
    event({
      id: "20000000-0000-4000-8000-000000000001",
      slug: "demo-seminar-integrasi-sistem",
      title: "Seminar Integrasi Sistem Kampus",
      summary: "Bagaimana sistem pembayaran, tiket, dan absensi saling bicara.",
      description:
        "Seminar ini membahas integrasi antarsistem di lingkungan kampus.\n\nPeserta mendapat sertifikat setelah hadir dan event ditutup.",
      starts_at: iso(5 * DAY),
      ends_at: iso(5 * DAY + 3 * HOUR),
    }),
    event({
      id: "20000000-0000-4000-8000-000000000002",
      slug: "demo-workshop-desain-antarmuka",
      title: "Workshop Desain Antarmuka untuk Pemula",
      org: orgHima,
      venue: "Lab Komputer 2",
      starts_at: iso(9 * DAY),
      ends_at: iso(9 * DAY + 4 * HOUR),
      capacity: 40,
      seats_taken: 33,
      seats_available: 7,
      price_idr: 0,
      is_free: true,
      requires_npm: true,
    }),
    event({
      id: "20000000-0000-4000-8000-000000000003",
      slug: "demo-lomba-debat-mahasiswa",
      title: "Lomba Debat Mahasiswa Antar Prodi",
      starts_at: iso(21 * DAY),
      ends_at: iso(21 * DAY + 6 * HOUR),
      registration_opens_at: iso(2 * DAY),
      registration_closes_at: iso(18 * DAY),
      price_idr: 50000,
      seats_taken: 0,
      seats_available: 64,
      capacity: 64,
    }),
    event({
      id: "20000000-0000-4000-8000-000000000004",
      slug: "demo-talkshow-karier",
      title: "Talkshow Karier Alumni",
      org: orgHima,
      starts_at: iso(12 * DAY),
      ends_at: iso(12 * DAY + 2 * HOUR),
      capacity: 80,
      seats_taken: 80,
      seats_available: 0,
      price_idr: 15000,
    }),
    event({
      id: "20000000-0000-4000-8000-000000000005",
      slug: "demo-bakti-sosial",
      title: "Bakti Sosial Ramadan",
      status: "closed",
      starts_at: iso(-20 * DAY),
      ends_at: iso(-20 * DAY + 5 * HOUR),
      registration_opens_at: iso(-40 * DAY),
      registration_closes_at: iso(-21 * DAY),
      price_idr: 0,
      is_free: true,
      seats_taken: 50,
      seats_available: 10,
      capacity: 60,
      closed_at: iso(-19 * DAY),
    }),
  ];
}

export function makeChannels(): PaymentChannel[] {
  const base = {
    type: "direct" as const,
    minimum_amount_idr: 10000,
    maximum_amount_idr: null,
    icon_url: null,
  };
  return [
    {
      ...base,
      code: "QRIS",
      name: "QRIS",
      group: "QRIS",
      fee_flat_idr: 750,
      fee_percent: 0.7,
      fee_customer_idr: 925,
      expiry_minutes: 45,
    },
    {
      ...base,
      code: "BRIVA",
      name: "BRI Virtual Account",
      group: "Virtual Account",
      fee_flat_idr: 4250,
      fee_percent: 0,
      fee_customer_idr: 4250,
      expiry_minutes: 120,
    },
    {
      ...base,
      code: "BNIVA",
      name: "BNI Virtual Account",
      group: "Virtual Account",
      fee_flat_idr: 4250,
      fee_percent: 0,
      fee_customer_idr: 4250,
      expiry_minutes: 120,
    },
    {
      ...base,
      code: "MANDIRIVA",
      name: "Mandiri Virtual Account",
      group: "Virtual Account",
      fee_flat_idr: 4250,
      fee_percent: 0,
      fee_customer_idr: 4250,
      expiry_minutes: 120,
    },
    {
      ...base,
      code: "BCAVA",
      name: "BCA Virtual Account",
      group: "Virtual Account",
      fee_flat_idr: 5500,
      fee_percent: 0,
      fee_customer_idr: 5500,
      expiry_minutes: 120,
    },
    {
      ...base,
      type: "redirect",
      code: "DANA",
      name: "DANA",
      group: "E-Wallet",
      fee_flat_idr: 0,
      fee_percent: 3,
      fee_customer_idr: 750,
      expiry_minutes: 45,
    },
    {
      ...base,
      type: "redirect",
      code: "SHOPEEPAY",
      name: "ShopeePay",
      group: "E-Wallet",
      fee_flat_idr: 0,
      fee_percent: 3,
      fee_customer_idr: 750,
      expiry_minutes: 45,
    },
    {
      ...base,
      code: "ALFAMART",
      name: "Alfamart",
      group: "Convenience Store",
      fee_flat_idr: 3000,
      fee_percent: 0,
      fee_customer_idr: 3000,
      expiry_minutes: 120,
    },
  ];
}

function ref(e: EventSeed) {
  return {
    id: e.id,
    slug: e.slug,
    title: e.title,
    starts_at: e.starts_at,
    ends_at: e.ends_at,
    org_name: e.org.name,
    status: e.status,
  };
}

export function makePayment(regId: string, overrides: Partial<Payment> = {}): Payment {
  return {
    id: `30000000-0000-4000-8000-${regId.slice(-12)}`,
    registration_id: regId,
    status: "UNPAID",
    method: "BRIVA",
    method_name: "BRI Virtual Account",
    amount_idr: 25000,
    fee_customer_idr: 4250,
    total_idr: 29250,
    merchant_ref: "EBH-0123456789abcdef0123456789abcdef",
    provider_ref: "DEV-T0000000001",
    checkout_url: "https://tripay.co.id/checkout/DEV-T0000000001",
    pay_code: "8808123456789012",
    pay_url: null,
    qr_string: null,
    qr_url: null,
    instructions: [
      {
        title: "Internet Banking",
        steps: [
          "Masuk ke akun internet banking BRI.",
          "Pilih menu Pembayaran, lalu BRIVA.",
          "Masukkan nomor Virtual Account di atas.",
          "Periksa total bayar, lalu konfirmasi.",
        ],
      },
    ],
    expires_at: iso(2 * HOUR),
    paid_at: null,
    superseded_at: null,
    simulated: true,
    created_at: iso(-5 * MIN),
    ...overrides,
  };
}

export function makeRegistrations(me: Me, events: EventSeed[]): Registration[] {
  const [seminar, workshop, , , baksos] = events as [
    EventSeed,
    EventSeed,
    EventSeed,
    EventSeed,
    EventSeed,
  ];
  const awaitingId = "40000000-0000-4000-8000-000000000001";
  const issuedId = "40000000-0000-4000-8000-000000000002";
  const certId = "40000000-0000-4000-8000-000000000003";
  const ticketIssued: Ticket = {
    id: "50000000-0000-4000-8000-000000000002",
    registration_id: issuedId,
    event: ref(workshop),
    status: "issued",
    version: 1,
    ready_to_scan: true,
    issued_at: iso(-1 * DAY),
    used_at: null,
  };
  const ticketUsed: Ticket = {
    id: "50000000-0000-4000-8000-000000000003",
    registration_id: certId,
    event: ref(baksos),
    status: "used",
    version: 1,
    ready_to_scan: true,
    issued_at: iso(-25 * DAY),
    used_at: iso(-20 * DAY + 20 * MIN),
  };
  const cert: Certificate = {
    id: "60000000-0000-4000-8000-000000000003",
    registration_id: certId,
    event: ref(baksos),
    serial: "001/SERT/BEM/X/2026",
    recipient_name: me.full_name,
    verify_code: "DEMOVERIFY0000000000000001",
    verify_url: "https://bemhim.dandi.biz.id/verify/DEMOVERIFY0000000000000001",
    current_version: 1,
    issued_at: iso(-19 * DAY),
    revoked_at: null,
    official: false,
  };
  return [
    {
      id: awaitingId,
      event: ref(seminar),
      user_id: me.id,
      status: "pending_payment",
      amount_idr: 25000,
      hold_until: iso(2 * HOUR),
      certificate_name: me.full_name,
      journey: {
        code: "awaiting_payment",
        flags: [],
        reason: null,
        next_action: { kind: "pay", deadline_at: iso(2 * HOUR) },
      },
      payment: makePayment(awaitingId),
      ticket: null,
      certificate: null,
      created_at: iso(-10 * MIN),
    },
    {
      id: issuedId,
      event: ref(workshop),
      user_id: me.id,
      status: "confirmed",
      amount_idr: 0,
      hold_until: null,
      certificate_name: me.full_name,
      journey: {
        code: "ticket_issued",
        flags: ["ready_to_scan"],
        reason: null,
        next_action: { kind: "show_ticket", deadline_at: null },
      },
      payment: null,
      ticket: ticketIssued,
      certificate: null,
      created_at: iso(-1 * DAY),
    },
    {
      id: certId,
      event: ref(baksos),
      user_id: me.id,
      status: "confirmed",
      amount_idr: 0,
      hold_until: null,
      certificate_name: me.full_name,
      journey: {
        code: "certificate_issued",
        flags: [],
        reason: null,
        next_action: { kind: "download_certificate", deadline_at: null },
      },
      payment: null,
      ticket: ticketUsed,
      certificate: cert,
      created_at: iso(-26 * DAY),
    },
  ];
}

export function makeActivity(): ActivityItem[] {
  return [
    {
      at: iso(-10 * MIN),
      action: "registration.created",
      title: "Anda mendaftar ke Seminar Integrasi Sistem Kampus",
      source_system: "core",
    },
    {
      at: iso(-1 * DAY),
      action: "ticket.issued",
      title: "Tiket Workshop Desain Antarmuka untuk Pemula terbit",
      source_system: "core",
    },
    {
      at: iso(-19 * DAY),
      action: "certificate.issued",
      title: "Sertifikat Bakti Sosial Ramadan terbit",
      source_system: "worker",
    },
    {
      at: iso(-20 * DAY + 20 * MIN),
      action: "attendance.recorded",
      title: "Kehadiran di Bakti Sosial Ramadan tercatat (Gerbang utara)",
      source_system: "absensi",
    },
  ];
}
