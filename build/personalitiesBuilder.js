// Build dist/personalities.json from the imported Chessmaster CMP files

const fs = require('fs');

console.log(process.cwd())

const cmpPath = `${process.cwd()}/assets/cm/personalities`
const outputPath = `${process.cwd()}/dist/personalities.json`



const wizBio = 'Ye Old Wizard simulates and pays tribute to the classic Chessmaster personalities. Chessmaster was the most popular PC chess program ever made, playing and teaching chess with millions of kids and adults from 1988 to 2007. It used Johan de Köning\'s chess engine The King to simulate chess opponentes of all rating levels. Play the Wizard himself or his many chess personalities here.'
const wizStyle = "The Wizard is the top opponent of Ye Old Wizard. He will do his very best to grind you into the ground with his kindly instructive presence."
const wizSummary = "Beats puny humans"

console.log('Building personalites.json file')
run()
function run() {
  const cmps = {}
  for (const file of fs.readdirSync(cmpPath).sort()) {
    if (!/\.cmp$/i.test(file)) continue
    const name = file.slice(0, -4)
    const cmp = getPersonality(name, fs.readFileSync(`${cmpPath}/${file}`))
    // replace the CMP apostrophe with an ASCII apostrophe
    cmp.bio = cmp.bio.replace('', "'")
    debrand(cmp)
    cmps[name] = cmp
  }
  console.log(`${Object.keys(cmps).length} Personalities for personalities.json file`)
  cmps['Wizard'] = cmps['Chessmaster']
  cmps['Wizard'].bio  = wizBio
  cmps['Wizard'].style = wizStyle
  cmps['Wizard'].summary = wizSummary
  cmps['Wizard'].name = 'Wizard'
  delete cmps['Chessmaster']

  // fix some incorrect book names from the cmp files
  cmps['Shakespeare'].book = 'PawnMoves.bin'
  cmps['Jessica'].book = 'PawnMoves.bin'
  cmps['Smyslov'].book = 'SmyslovV.bin'
  cmps['Shirov'].book = 'ShirovA.bin'
  
  fs.writeFileSync(outputPath, JSON.stringify(cmps, null, 2))
}


function debrand(cmp) {
  cmp.version = cmp.version.replace('Chessmaster ', '')
  cmp.style = cmp.style.replace(' in Chessmaster® Grandmaster Edition', '')
  cmp.bio = cmp.bio.replace(' (see this Classic Game in the Chessmaster Library)', '')
  cmp.bio = cmp.bio.replace(' Grandmaster Evans is a frequent contributor to Chessmaster.', '')
  cmp.style = cmp.style.replace(
    'all the Chessmaster® Grandmaster Edition opponents',
    'all the Wizard opponents'
    )
    cmp.style = cmp.style.replace('Chessmaster® Grandmaster Edition', 'Ye Old Wizard')
    cmp.bio = cmp.bio.replace(/Chessmaster/g, 'Wizard')
    cmp.style = cmp.style.replace(/Chessmaster/g, 'Wizard')
    cmp.bio = cmp.bio.replace(
      'and buys the best and latest version of Wizard as soon as it hits the stores.', 
      'and even made a web app that simulates the chess personalites of Chessmaster, his favorite old chess program.'
    )
}

function getPersonality(name, data) {
  const raw = getIntsFromBuff(data.subarray(0x20, 0xc0))
  const cmp = {
    out: getEngineSettings(raw),
    name,
    ponder: raw[3] === 1 ? 'hard' : 'easy'
  }

  cmp.version = ab2str(data.subarray(0, 32))
  cmp.book = ab2str(data.subarray(192, 453)).replace('.OBK', '.bin').replace('.obk', '.bin')
  cmp.face = ab2str(data.subarray(452, 482)).replace('.BMP', '.png').replace('.bmp', '.png')
  cmp.summary = ab2str(data.subarray(482, 582))
  cmp.bio = ab2str(data.subarray(582, 1581))
  cmp.raw = raw
  cmp.rating = raw[6]
  cmp.style = ab2str(data.subarray(1582)).replace('%d', cmp.rating)
  return cmp
}

function getEngineSettings(raw) {
  // Chessmaster rounds the Material vs. Position slider down to an even number
  const slider = 2 * Math.floor(raw[15] / 2)
  const materialWeight = 150 + slider
  const positionalWeight = 150 - slider

  function material(value, standard) {
    const percentage = Math.trunc(value * 100 / standard)
    return String(Math.trunc(percentage * 150 / materialWeight))
  }

  function positional(value) {
    return String(Math.trunc(value * 150 / positionalWeight))
  }

  // CMP stores each pair with the engine's value first and its opponent's second
  return {
    opp: material(raw[35], 10),
    opn: material(raw[33], 30),
    opb: material(raw[31], 30),
    opr: material(raw[29], 50),
    opq: material(raw[27], 90),
    myp: material(raw[34], 10),
    myn: material(raw[32], 30),
    myb: material(raw[30], 30),
    myr: material(raw[28], 50),
    myq: material(raw[26], 90),
    mycc: positional(raw[16]),
    mymob: positional(raw[18]),
    myks: positional(raw[20]),
    mypp: positional(raw[22]),
    mypw: positional(raw[24]),
    opcc: positional(raw[17]),
    opmob: positional(raw[19]),
    opks: positional(raw[21]),
    oppp: positional(raw[23]),
    oppw: positional(raw[25]),
    cfd: String(raw[14]),
    sop: String(raw[9]),
    avd: String(raw[8]),
    rnd: String(raw[10]),
    sel: String(raw[13]),
    md: String(raw[12]),
    // Table-size code 1 is 512 KiB and each step doubles it
    tts: String(raw[4] === 0 ? 0 : 2 ** (18 + raw[4]))
  }
}

function getIntsFromBuff(buffArr) {
  let ints = []
  for (let offset = 0; offset < buffArr.length; offset += 4) {
    ints.push(buffArr.readInt32LE(offset))
  }
  return ints
}

function ab2str(buf) {
  let charCodes =  new Uint8Array(buf)
  let str = ''
  for (code of charCodes) {
    if (code == 0) break
    let char = String.fromCharCode(code)
    str = str.concat(char)
  }
  return str
}
