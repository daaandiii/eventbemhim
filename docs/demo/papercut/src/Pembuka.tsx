// Pembuka: masalah (empat langkah di empat tempat) -> satu alur EventBEMHIM -> tiga sistem terhubung.
import React from 'react';
import {AbsoluteFill, useCurrentFrame} from 'remotion';
import {C, FONT} from './lib/tokens';
import {Card, Disc, Paper, Pill, PopIn, Slab, StampMark} from './lib/paper/kit';
import {GraphPaper} from './lib/paper/look';
import {TornTitle} from './lib/paper/hook';
import {CameraPush} from './lib/paper/kit';
import {CutSeries} from './lib/paper/transitions';
import {Arrow, Banner16, Frame, Node, Room16, Sfx} from './parts';
import {cue, lineEnd, partFrames} from './vo';

const P = 'pembuka';
const DUR = partFrames(P);
const T2 = cue(P, 'p2') - 6;
const T3 = cue(P, 'p3') - 6;

const Masalah: React.FC = () => {
  const at = (w: string) => cue(P, 'p1', w);
  return (
    <AbsoluteFill>
      <CameraPush dur={T2} to={1.06} origin="50% 55%">
        <Room16 color="terracotta" floorY={880} />
        <PopIn at={at('formulir')} seed="form" origin="330px 520px">
          <Sfx at={at('formulir')} name="pop" volume={0.4} />
          <Card x={200} y={350} w={260} h={340} lines={7} rot={-4} seed="form" />
          <Pill x={330} y={340} text="FORMULIR" bg={C.purple} size={26} rot={-4} />
        </PopIn>
        <PopIn at={at('bukti')} seed="chat" origin="760px 520px">
          <Sfx at={at('bukti')} name="pop" volume={0.4} />
          <Paper lift={8}>
            <Slab x={640} y={310} w={240} h={420} color="#2B2B30" r={30} rot={3} />
            <Slab x={656} y={340} w={208} h={360} color={C.screen} r={12} rot={3} />
          </Paper>
          <Paper lift={5}>
            <Slab x={676} y={420} w={176} h={70} color={C.creamHi} r={18} rot={3} />
            <Slab x={700} y={510} w={150} h={110} color={C.metal} r={10} rot={3} />
          </Paper>
          <div style={{position: 'absolute', left: 690, top: 440, rotate: '3deg', fontFamily: FONT.label, fontWeight: 800, fontSize: 22, color: C.ink}}>bukti tf</div>
          <Pill x={760} y={760} text="CHAT" bg={C.go} size={26} rot={3} />
        </PopIn>
        <PopIn at={at('absen')} seed="absen" origin="1170px 520px">
          <Sfx at={at('absen')} name="pop" volume={0.4} />
          <Paper lift={8}>
            <Slab x={1040} y={330} w={260} h={380} color={C.wood} shade={C.woodLo} shadeH={0.05} r={10} rot={-2} />
            <Slab x={1060} y={370} w={220} h={320} color={C.creamHi} r={3} rot={-2} />
            <Slab x={1120} y={316} w={100} h={34} color={C.metal} shade={C.metalLo} r={6} rot={-2} />
          </Paper>
          {[0, 1, 2, 3, 4, 5].map((i) => (
            <div key={i} style={{position: 'absolute', left: 1082, top: 400 + i * 46, width: 170, height: 6, borderRadius: 3, background: '#8C8274', rotate: '-2deg'}} />
          ))}
          <Pill x={1170} y={740} text="DAFTAR HADIR" bg={C.ink} size={24} rot={-2} />
        </PopIn>
        <PopIn at={at('sertifikat')} seed="sert" origin="1580px 520px">
          <Sfx at={at('sertifikat')} name="pop" volume={0.4} />
          {[3, 2, 1, 0].map((i) => (
            <Card key={i} x={1450 + i * 14} y={360 + i * 12} w={270} h={200} lines={3} rot={4 - i * 3} seed={`s${i}`} color={C.creamHi} />
          ))}
          <Paper lift={5}><Disc x={1660} y={520} d={70} color={C.brass} shade={C.brassLo} /></Paper>
          <Pill x={1590} y={680} text="SATU PER SATU" bg={C.nogo} size={24} rot={2} />
        </PopIn>
      </CameraPush>
      <StampMark at={lineEnd(P, 'p1') - 14} x={960} y={560} text="RIBET" size={120} rot={-9} />
      <Sfx at={lineEnd(P, 'p1') - 14} name="stamp" volume={0.6} />
      <Banner16 text="4 langkah, 4 tempat" at={8} seed="m" />
    </AbsoluteFill>
  );
};

const Alur: React.FC = () => {
  const f = useCurrentFrame();
  const at = (w: string) => cue(P, 'p2', w) - T2;
  const steps = ['DAFTAR', 'BAYAR', 'TIKET', 'HADIR', 'SERTIFIKAT'];
  const s0 = at('menyatukan');
  return (
    <AbsoluteFill>
      <CameraPush dur={T3 - T2} to={1.05}>
        <Room16 color="navy" floorY={930} />
        <Paper lift={6}><Slab x={180} y={700} w={1560} h={26} color={C.tape} r={4} /></Paper>
        {steps.map((s, i) => (
          <PopIn key={s} at={s0 + i * 5} seed={s} origin={`${290 + i * 335}px 712px`}>
          <Sfx at={s0 + i * 5} name="pop" volume={0.4} />
            <Pill x={290 + i * 335} y={712} text={s} bg={i === 4 ? C.go : C.cream} color={i === 4 ? '#fff' : C.ink} size={36} rot={(i % 2 ? 2 : -2)} />
          </PopIn>
        ))}
        <PopIn at={at('event|ivent')} seed="judul" origin="960px 400px">
          <Sfx at={at('event|ivent')} name="pop" volume={0.4} />
          <div style={{position: 'absolute', left: 0, right: 0, top: 290, display: 'flex', justifyContent: 'center'}}>
            <TornTitle lines={[['EventBEMHIM']]} hot={['EventBEMHIM']} size={150} seed="judul" step={Math.floor(f / 2)} />
          </div>
        </PopIn>
        <Pill x={960} y={560} text="KELOMPOK 3" bg={C.ink} size={30} />
      </CameraPush>
      <Banner16 text="Satu alur" at={4} seed="a" />
    </AbsoluteFill>
  );
};

const Tiga: React.FC = () => {
  const at = (w: string) => cue(P, 'p3', w) - T3;
  const core = at('layanan'), pay = at('pemen|payment|tripay'), abs = at('absensi');
  return (
    <AbsoluteFill>
      <CameraPush dur={DUR - T3} to={1.05} origin="50% 55%">
        <GraphPaper tint="#C9C1B2" />
        <Node x={960} y={440} w={470} h={160} title="Layanan event utama" sub="daftar, tiket, sertifikat" color={C.brand} ink="#fff" at={core} />
        <Node x={430} y={790} w={420} h={150} title="Tripay" sub="payment gateway" color={C.amber} at={pay} />
        <Node x={1490} y={790} w={420} h={150} title="Absensi QR" sub="sistem mitra, basis data sendiri" color={C.sage} at={abs} />
        <Arrow a={[620, 720]} b={[790, 530]} at={pay + 8} bend={-40} label="bayar" />
        <Arrow a={[1300, 720]} b={[1130, 530]} at={abs + 8} bend={40} label="hadir" />
      </CameraPush>
      <Banner16 text="3 sistem, saling terhubung" at={6} seed="t" />
    </AbsoluteFill>
  );
};

export const Pembuka: React.FC = () => (
  <Frame dur={DUR}>
    <CutSeries
      scenes={[
        {id: 'masalah', component: Masalah, durationInFrames: T2},
        {id: 'alur', component: Alur, durationInFrames: T3 - T2},
        {id: 'tiga', component: Tiga, durationInFrames: DUR - T3},
      ]}
      cuts={{alur: {kind: 'tearAway', x: 960}, tiga: {kind: 'whip'}}}
    />
  </Frame>
);
