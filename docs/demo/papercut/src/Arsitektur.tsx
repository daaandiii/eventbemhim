// Arsitektur: diagram kertas yang tersusun mengikuti narasi a1 (jalur permintaan), a2 (outbox, RabbitMQ,
// worker, DLQ), a3 (Tripay callback HMAC, absensi mitra lewat webhook).
import React from 'react';
import {useCurrentFrame} from 'remotion';
import {C} from './lib/tokens';
import {CameraPush, Disc, Paper, Pill, PopIn, StampMark} from './lib/paper/kit';
import {GraphPaper} from './lib/paper/look';
import {Arrow, Banner16, Frame, Node, Sfx} from './parts';
import {cue, partFrames} from './vo';

const P = 'arsitektur';
const DUR = partFrames(P);

export const Arsitektur: React.FC = () => {
  const f = useCurrentFrame();
  const a1 = (w: string) => cue(P, 'a1', w);
  const a2 = (w: string) => cue(P, 'a2', w);
  const a3 = (w: string) => cue(P, 'a3', w);
  const web = a1('aplikasi'), gw = a1('gateway|getwei|gétwei'), core = a1('inti'), db = a1('postgres|basis');
  const outbox = a2('outbox|aut'), mq = a2('rabbit|rebit'), worker = a2('worker|woker'), dlq = a2('dead|ded');
  const pay = a3('tripay|tripei'), hmac = a3('hmac|ha'), abs = a3('absensi'), hook = a3('webhook|webhuk');
  const banners: [number, string][] = [[cue(P, 'a1'), 'Jalur permintaan'], [cue(P, 'a2'), 'Outbox + RabbitMQ'], [cue(P, 'a3'), 'Semua pesan bertanda tangan']];
  const cur = banners.filter(([t]) => f >= t).pop();
  return (
    <Frame dur={DUR}>
      <CameraPush dur={DUR} to={1.04} origin="55% 50%">
        <GraphPaper tint="#CFC6B5" />
        {/* a1: jalur permintaan */}
        <Node x={210} y={300} w={300} h={140} title="Aplikasi web" sub="peserta dan panitia" at={web} />
        <Node x={590} y={300} w={280} h={140} title="Gateway" sub="nginx, satu pintu masuk" color={C.creamHi} at={gw} />
        <Node x={990} y={300} w={330} h={150} title="Layanan inti" sub="Go, REST API" color={C.brand} ink="#fff" at={core} />
        <Node x={1460} y={300} w={330} h={150} title="PostgreSQL" sub="data inti" color={C.metal} at={db} />
        <Arrow a={[360, 300]} b={[440, 300]} at={gw + 4} />
        <Arrow a={[730, 300]} b={[815, 300]} at={core + 4} />
        <Arrow a={[1155, 300]} b={[1285, 300]} at={db + 4} />
        {/* a2: outbox -> RabbitMQ -> worker, gagal berulang -> DLQ */}
        <PopIn at={outbox} seed="outbox" origin="1460px 400px">
          <Sfx at={outbox} name="pop" volume={0.4} />
          <Pill x={1460} y={400} text="OUTBOX" bg={C.ink} size={28} rot={-3} />
        </PopIn>
        <Node x={1460} y={600} w={330} h={140} title="RabbitMQ" sub="antrean pesan" color={C.amber} at={mq} />
        <Node x={990} y={600} w={330} h={140} title="Worker" sub="tiket, email, sertifikat" color={C.creamHi} at={worker} />
        <Node x={1460} y={880} w={360} h={130} title="Dead letter queue" sub="gagal berkali-kali" color={C.nogo} ink="#fff" at={dlq} />
        <Arrow a={[1460, 425]} b={[1460, 520]} at={mq + 4} />
        <Arrow a={[1290, 600]} b={[1165, 600]} at={worker + 4} />
        <Arrow a={[1460, 675]} b={[1460, 805]} at={dlq + 2} color="#F2B8AE" />
        {/* a3: sistem luar */}
        <Node x={330} y={640} w={330} h={140} title="Tripay" sub="payment gateway" color={C.amber} at={pay} />
        <Arrow a={[500, 600]} b={[830, 380]} at={hmac} bend={-60} label="callback HMAC" />
        <Node x={430} y={900} w={400} h={140} title="Absensi QR mitra" sub="layanan dan basis data sendiri" color={C.sage} at={abs} />
        <PopIn at={abs + 6} seed="absdb" origin="670px 900px">
          <Sfx at={abs + 6} name="pop" volume={0.4} />
          <Paper lift={5}><Disc x={680} y={900} d={74} color={C.metal} shade={C.metalLo} /></Paper>
          <Pill x={680} y={900} text="DB" bg={C.ink} size={20} />
        </PopIn>
        <Arrow a={[600, 835]} b={[880, 390]} at={hook} bend={-60} label="webhook bertanda tangan" />
        <StampMark at={hook + 18} x={1660} y={160} text="HMAC" color={C.go} size={58} rot={8} />
      <Sfx at={hook + 18} name="stamp" volume={0.6} />
      </CameraPush>
      {cur ? <Banner16 key={cur[1]} text={cur[1]} at={cur[0] + 2} seed={cur[1]} y={40} /> : null}
    </Frame>
  );
};
