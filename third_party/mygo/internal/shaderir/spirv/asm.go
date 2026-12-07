package spirv

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// The opcodes, enumerants and extended instructions that the package
// reads and writes, as the SPIR-V specification numbers them.
const (
	opNop               = 0
	opUndef             = 1
	opSourceContinued   = 2
	opSource            = 3
	opSourceExtension   = 4
	opName              = 5
	opMemberName        = 6
	opString            = 7
	opLine              = 8
	opExtension         = 10
	opExtInstImport     = 11
	opExtInst           = 12
	opMemoryModel       = 14
	opEntryPoint        = 15
	opExecutionMode     = 16
	opCapability        = 17
	opTypeVoid          = 19
	opTypeBool          = 20
	opTypeInt           = 21
	opTypeFloat         = 22
	opTypeVector        = 23
	opTypeMatrix        = 24
	opTypeImage         = 25
	opTypeSampler       = 26
	opTypeSampledImage  = 27
	opTypeArray         = 28
	opTypeRuntimeArray  = 29
	opTypeStruct        = 30
	opTypePointer       = 32
	opTypeFunction      = 33
	opConstantTrue      = 41
	opConstantFalse     = 42
	opConstant          = 43
	opConstantComposite = 44
	opConstantNull      = 46
	opFunction          = 54
	opFunctionParameter = 55
	opFunctionEnd       = 56
	opFunctionCall      = 57
	opVariable          = 59
	opLoad              = 61
	opStore             = 62
	opCopyMemory        = 63
	opAccessChain       = 65
	opDecorate          = 71
	opMemberDecorate    = 72
	opDecorationGroup   = 73
	opGroupDecorate     = 74
	opGroupMemberDec    = 75
	opVectorExtractDyn  = 77
	opVectorShuffle     = 79
	opCompositeConst    = 80
	opCompositeExtract  = 81
	opTranspose         = 84
	opImageFetch        = 95
	opImageWrite        = 99
	opImage             = 100
	opImageQuerySizeLod = 103
	opConvertFToU       = 109
	opConvertFToS       = 110
	opConvertSToF       = 111
	opConvertUToF       = 112
	opBitcast           = 124
	opSNegate           = 126
	opFNegate           = 127
	opIAdd              = 128
	opFAdd              = 129
	opISub              = 130
	opFSub              = 131
	opIMul              = 132
	opFMul              = 133
	opUDiv              = 134
	opSDiv              = 135
	opFDiv              = 136
	opUMod              = 137
	opSRem              = 138
	opFMod              = 141
	opVectorTimesScalar = 142
	opMatrixTimesScalar = 143
	opVectorTimesMatrix = 144
	opMatrixTimesVector = 145
	opMatrixTimesMatrix = 146
	opDot               = 148
	opAll               = 155
	opLogicalEqual      = 164
	opLogicalNotEqual   = 165
	opLogicalOr         = 166
	opLogicalAnd        = 167
	opLogicalNot        = 168
	opSelect            = 169
	opIEqual            = 170
	opINotEqual         = 171
	opUGreaterThan      = 172
	opSGreaterThan      = 173
	opUGreaterThanEqual = 174
	opSGreaterThanEqual = 175
	opULessThan         = 176
	opSLessThan         = 177
	opULessThanEqual    = 178
	opSLessThanEqual    = 179
	opFOrdEqual         = 180
	opFUnordNotEqual    = 183
	opFOrdLessThan      = 184
	opFOrdGreaterThan   = 186
	opFOrdLessThanEqual = 188
	opFOrdGreaterEqual  = 190
	opShiftRightLogical = 194
	opShiftRightArith   = 195
	opShiftLeftLogical  = 196
	opBitwiseOr         = 197
	opBitwiseXor        = 198
	opBitwiseAnd        = 199
	opNot               = 200
	opDPdx              = 207
	opDPdy              = 208
	opFwidth            = 209
	opControlBarrier    = 224
	opMemoryBarrier     = 225
	opAtomicStore       = 228
	opPhi               = 245
	opLoopMerge         = 246
	opSelectionMerge    = 247
	opLabel             = 248
	opBranch            = 249
	opBranchConditional = 250
	opSwitch            = 251
	opKill              = 252
	opReturn            = 253
	opReturnValue       = 254
	opUnreachable       = 255
	opLifetimeStart     = 256
	opLifetimeStop      = 257
	opNoLine            = 317
	opModuleProcessed   = 330
	opExecutionModeId   = 331
	opDecorateId        = 332
	opTerminateInvoc    = 4416
	opDecorateString    = 5632
	opMemberDecorateStr = 5633
	opDemoteToHelper    = 5380

	capShader         = 1
	capImageQuery     = 50
	capDemoteToHelper = 5379

	storageUniformConstant = 0
	storageInput           = 1
	storageUniform         = 2
	storageOutput          = 3
	storagePrivate         = 6
	storageFunction        = 7

	decorationBlock         = 2
	decorationColMajor      = 5
	decorationArrayStride   = 6
	decorationMatrixStride  = 7
	decorationBinding       = 33
	decorationDescriptorSet = 34
	decorationOffset        = 35

	dim2D           = 1
	imageOperandLod = 0x2

	// GLSL.std.450's instructions.
	glslFAbs        = 4
	glslSAbs        = 5
	glslFSign       = 6
	glslSSign       = 7
	glslFloor       = 8
	glslCeil        = 9
	glslFract       = 10
	glslRadians     = 11
	glslDegrees     = 12
	glslSin         = 13
	glslCos         = 14
	glslTan         = 15
	glslAsin        = 16
	glslAcos        = 17
	glslAtan        = 18
	glslAtan2       = 25
	glslPow         = 26
	glslExp         = 27
	glslLog         = 28
	glslExp2        = 29
	glslLog2        = 30
	glslSqrt        = 31
	glslInverseSqrt = 32
	glslUMin        = 38
	glslSMin        = 39
	glslUMax        = 41
	glslSMax        = 42
	glslUClamp      = 44
	glslSClamp      = 45
	glslFMix        = 46
	glslStep        = 48
	glslLength      = 66
	glslDistance    = 67
	glslCross       = 68
	glslNormalize   = 69
	glslFaceForward = 70
	glslReflect     = 71
	glslRefract     = 72
	glslNMin        = 79
	glslNMax        = 80
	glslNClamp      = 81
)

const magic = 0x07230203

// inst is an instruction: its words, the first its opcode and count.
type inst []uint32

func (in inst) op() uint32 { return in[0] & 0xffff }

func mkInst(op uint32, operands ...uint32) inst {
	in := make(inst, 1+len(operands))
	in[0] = uint32(len(in))<<16 | op
	copy(in[1:], operands)
	return in
}

// str returns the words of a literal string, nul-terminated.
func str(s string) []uint32 {
	b := append([]byte(s), 0)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	w := make([]uint32, len(b)/4)
	for i := range w {
		w[i] = uint32(b[4*i]) | uint32(b[4*i+1])<<8 | uint32(b[4*i+2])<<16 | uint32(b[4*i+3])<<24
	}
	return w
}

// decodeStr returns the literal string at the start of w.
func decodeStr(w []uint32) string {
	var sb strings.Builder
	for _, x := range w {
		for k := 0; k < 4; k++ {
			c := byte(x >> (8 * k))
			if c == 0 {
				return sb.String()
			}
			sb.WriteByte(c)
		}
	}
	return sb.String()
}

// The sections of a module, in the order of its logical layout.
const (
	secCapability = iota
	secExtension
	secExtInstImport
	secMemoryModel
	secEntryPoint
	secExecutionMode
	secDebugSource
	secDebugName
	secModuleProcessed
	secAnnotation
	secGlobal
	secFunction
	numSections
)

// module is a SPIR-V module as sections of instructions.
type module struct {
	version, generator, bound uint32
	sec                       [numSections][]inst
}

// parse reads the module of words.
func parse(words []uint32) (*module, error) {
	if len(words) < 5 || words[0] != magic {
		return nil, errors.New("spirv: not a SPIR-V module")
	}
	m := &module{version: words[1], generator: words[2], bound: words[3]}
	inFunc := false
	section := secCapability
	for i := 5; i < len(words); {
		n := int(words[i] >> 16)
		if n == 0 || i+n > len(words) {
			return nil, fmt.Errorf("spirv: bad instruction at word %d", i)
		}
		in := inst(words[i : i+n : i+n])
		i += n
		var s int
		switch op := in.op(); {
		case inFunc || op == opFunction:
			s = secFunction
			inFunc = op != opFunctionEnd
		case op == opCapability:
			s = secCapability
		case op == opExtension:
			s = secExtension
		case op == opExtInstImport:
			s = secExtInstImport
		case op == opMemoryModel:
			s = secMemoryModel
		case op == opEntryPoint:
			s = secEntryPoint
		case op == opExecutionMode || op == opExecutionModeId:
			s = secExecutionMode
		case op == opString || op == opSource || op == opSourceContinued || op == opSourceExtension:
			s = secDebugSource
		case op == opName || op == opMemberName:
			s = secDebugName
		case op == opModuleProcessed:
			s = secModuleProcessed
		case op == opDecorate || op == opMemberDecorate || op == opDecorationGroup || op == opGroupDecorate ||
			op == opGroupMemberDec || op == opDecorateId || op == opDecorateString || op == opMemberDecorateStr:
			s = secAnnotation
		default:
			s = secGlobal
		}
		if s < section && !(s == secGlobal && section == secGlobal) {
			return nil, fmt.Errorf("spirv: instruction %d out of the module's layout", in.op())
		}
		section = s
		m.sec[s] = append(m.sec[s], in)
	}
	return m, nil
}

// words returns the module's binary.
func (m *module) words() []uint32 {
	out := []uint32{magic, m.version, m.generator, m.bound, 0}
	for _, s := range m.sec {
		for _, in := range s {
			out = append(out, in...)
		}
	}
	return out
}

// resultID returns the id an instruction of a function's body defines, or
// 0.
func resultID(in inst) uint32 {
	switch in.op() {
	case opStore, opCopyMemory, opBranch, opBranchConditional, opSwitch, opKill, opReturn, opReturnValue,
		opUnreachable, opSelectionMerge, opLoopMerge, opLine, opNoLine, opNop, opImageWrite, opControlBarrier,
		opMemoryBarrier, opAtomicStore, opLifetimeStart, opLifetimeStop, opTerminateInvoc, opDemoteToHelper,
		opFunctionEnd:
		return 0
	case opLabel:
		return in[1]
	}
	if len(in) > 2 {
		return in[2]
	}
	return 0
}

// Bytes returns words as bytes, little endian, as a scene.EffectCode
// keeps a module (Compiled).
func Bytes(words []uint32) []byte {
	b := make([]byte, 4*len(words))
	for i, w := range words {
		b[4*i], b[4*i+1], b[4*i+2], b[4*i+3] = byte(w), byte(w>>8), byte(w>>16), byte(w>>24)
	}
	return b
}

// Words returns the words of a module in b, little endian, as Bytes
// writes it.
func Words(b []byte) []uint32 {
	w := make([]uint32, len(b)/4)
	for i := range w {
		w[i] = uint32(b[4*i]) | uint32(b[4*i+1])<<8 | uint32(b[4*i+2])<<16 | uint32(b[4*i+3])<<24
	}
	return w
}

func f32bits(f float64) uint32 { return math.Float32bits(float32(f)) }
