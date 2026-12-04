// Comando tabelasrtc gera internal/rtc/tabelas.json.gz a partir das tabelas
// oficiais da Calculadora de Tributos da Reforma (Receita Federal/SERPRO):
// https://github.com/ReceitaFederal/calculadora-rtc-regime-regular (licença MIT).
//
// Aplica as migrações Flyway do repositório (em ordem, num SQLite em memória)
// e exporta só o que a NFS-e usa: CST, cClassTrib aplicáveis à NFS-e,
// indicadores de operação (cIndOp), a ligação item LC 116 × NBS × cIndOp ×
// cClassTrib, a lista da LC 116 e a NBS, cada linha com sua vigência.
//
// Uso (normalmente pelo scripts/atualizar-tabelas-rtc.sh):
//
//	go run ./cmd/tabelasrtc --repo <checkout do calculadora-rtc-regime-regular> --commit <hash>
package main

import (
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/leandrodaf/nfse-emissor/internal/rtc"
)

// tipoNFSe é o TPDF_ID da NFS-e na tabela TIPO_DFE (modelo 91).
const tipoNFSe = 10

func main() {
	repo := flag.String("repo", "", "checkout do calculadora-rtc-regime-regular")
	commit := flag.String("commit", "", "commit do checkout (vai para a origem das tabelas)")
	saida := flag.String("saida", "internal/rtc/tabelas.json.gz", "arquivo gerado")
	flag.Parse()
	if *repo == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := gerar(context.Background(), *repo, *commit, *saida); err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func gerar(ctx context.Context, repo, commit, saida string) error {
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(0)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // banco em memória: uma conexão só
	if err := migrar(ctx, db, filepath.Join(repo, "flyway", "sql")); err != nil {
		return err
	}
	t, err := exportar(ctx, db)
	if err != nil {
		return err
	}
	t.Origem.Commit = commit
	if err := t.Conferir(); err != nil {
		return fmt.Errorf("tabelas exportadas inconsistentes: %w", err)
	}

	f, err := os.Create(saida)
	if err != nil {
		return err
	}
	defer f.Close()
	zw, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	enc := json.NewEncoder(zw)
	if err := enc.Encode(t); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	fmt.Printf("%s: %d CST, %d cClassTrib, %d cIndOp, %d ligações LC 116 × NBS, %d NBS (base %s)\n",
		saida, len(t.CST), len(t.Classificacoes), len(t.Indicadores), len(t.Servicos), len(t.NBS), t.Origem.VersaoBase)
	return nil
}

var reVersao = regexp.MustCompile(`^V(\d+)__.*\.sql$`)

// migrar aplica, como o Flyway: beforeMigrate, a base B0001, as V* em ordem
// numérica e o afterMigrate. Checagem de chave estrangeira desligada (só
// exportamos dados; ao fim, o foreign_key_check confere a integridade).
func migrar(ctx context.Context, db *sql.DB, dir string) error {
	criacao := filepath.Join(dir, "criacao")
	arquivos := []string{filepath.Join(criacao, "beforeMigrate.sql")}
	base, _ := filepath.Glob(filepath.Join(criacao, "B*.sql"))
	if len(base) != 1 {
		return fmt.Errorf("esperava um script base B*.sql em %s, achei %d", criacao, len(base))
	}
	arquivos = append(arquivos, base...)
	versoes, _ := filepath.Glob(filepath.Join(dir, "manutencao", "V*.sql"))
	num := func(p string) int {
		m := reVersao.FindStringSubmatch(filepath.Base(p))
		if m == nil {
			return -1
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}
	slices.SortFunc(versoes, func(a, b string) int { return num(a) - num(b) })
	arquivos = append(arquivos, versoes...)
	arquivos = append(arquivos, filepath.Join(criacao, "afterMigrate.sql"))

	for _, arq := range arquivos {
		b, err := os.ReadFile(arq)
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, semForeignKeysOn(string(b))); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(arq), err)
		}
	}
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return errors.New("banco gerado com chaves estrangeiras quebradas")
	}
	return rows.Err()
}

var reFKOn = regexp.MustCompile(`(?im)^\s*PRAGMA\s+foreign_keys\s*=\s*ON\s*;`)

func semForeignKeysOn(s string) string { return reFKOn.ReplaceAllString(s, "") }

func exportar(ctx context.Context, db *sql.DB) (*rtc.Tabelas, error) {
	t := &rtc.Tabelas{}
	q := func(consulta string, ler func(*sql.Rows) error) error {
		rows, err := db.QueryContext(ctx, consulta)
		if err != nil {
			return fmt.Errorf("%w\n%s", err, consulta)
		}
		defer rows.Close()
		for rows.Next() {
			if err := ler(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	fim := func(s sql.NullString) string { return s.String }

	if err := q(`SELECT VRBD_VERSAO_BASE_DADO, VRBD_DATA FROM VERSAO_BASE_DADO ORDER BY VRBD_ID DESC LIMIT 1`,
		func(r *sql.Rows) error { return r.Scan(&t.Origem.VersaoBase, &t.Origem.DataBase) }); err != nil {
		return nil, err
	}

	// cClassTrib usados pela NFS-e (TIPO_DFE_CLASSIFICACAO), com o CST e as
	// reduções de alíquota da CBS e do IBS.
	if err := q(`SELECT c.CLTR_CD, c.CLTR_DESCRICAO, s.SITR_CD, COALESCE(c.CLTR_NOMENCLATURA, ''), c.CLTR_TIPO_ALIQUOTA,
			MAX(c.CLTR_INICIO_VIGENCIA, d.TDCL_INICIO_VIGENCIA),
			CASE WHEN c.CLTR_FIM_VIGENCIA IS NULL THEN d.TDCL_FIM_VIGENCIA
			     WHEN d.TDCL_FIM_VIGENCIA IS NULL THEN c.CLTR_FIM_VIGENCIA
			     ELSE MIN(c.CLTR_FIM_VIGENCIA, d.TDCL_FIM_VIGENCIA) END,
			COALESCE((SELECT MAX(PERE_VALOR) FROM PERCENTUAL_REDUCAO WHERE PERE_CLTR_ID = c.CLTR_ID AND PERE_TBTO_ID = 2), 0),
			COALESCE((SELECT MAX(PERE_VALOR) FROM PERCENTUAL_REDUCAO WHERE PERE_CLTR_ID = c.CLTR_ID AND PERE_TBTO_ID IN (3, 4)), 0)
		FROM CLASSIFICACAO_TRIBUTARIA c
		JOIN SITUACAO_TRIBUTARIA s ON s.SITR_ID = c.CLTR_SITR_ID
		JOIN TIPO_DFE_CLASSIFICACAO d ON d.TDCL_CLTR_ID = c.CLTR_ID AND d.TDCL_TPDF_ID = `+strconv.Itoa(tipoNFSe)+`
		ORDER BY c.CLTR_CD, 6`,
		func(r *sql.Rows) error {
			var c rtc.Classificacao
			var f sql.NullString
			if err := r.Scan(&c.Codigo, &c.Descricao, &c.CST, &c.Nomenclatura, &c.TipoAliquota, &c.Inicio, &f,
				&c.ReducaoCBS, &c.ReducaoIBS); err != nil {
				return err
			}
			c.Fim = fim(f)
			if c.Fim != "" && c.Fim < c.Inicio {
				return nil // vigências que não se cruzam
			}
			t.Classificacoes = append(t.Classificacoes, c)
			return nil
		}); err != nil {
		return nil, err
	}

	// CST que aparecem nas classificações da NFS-e (os do IS ficam de fora).
	if err := q(`SELECT SITR_CD, SITR_DESCRICAO, SITR_INICIO_VIGENCIA, SITR_FIM_VIGENCIA FROM SITUACAO_TRIBUTARIA
		WHERE SITR_ID IN (SELECT c.CLTR_SITR_ID FROM CLASSIFICACAO_TRIBUTARIA c
			JOIN TIPO_DFE_CLASSIFICACAO d ON d.TDCL_CLTR_ID = c.CLTR_ID AND d.TDCL_TPDF_ID = `+strconv.Itoa(tipoNFSe)+`)
		ORDER BY SITR_CD, SITR_INICIO_VIGENCIA`,
		func(r *sql.Rows) error {
			var s rtc.CST
			var f sql.NullString
			if err := r.Scan(&s.Codigo, &s.Descricao, &s.Inicio, &f); err != nil {
				return err
			}
			s.Fim = fim(f)
			t.CST = append(t.CST, s)
			return nil
		}); err != nil {
		return nil, err
	}

	if err := q(`SELECT IOIC_CD, IOIC_LOCAL_INCIDENCIA, COALESCE(IOIC_TIPO_OPERACAO, ''), IOIC_INICIO_VIGENCIA, IOIC_FIM_VIGENCIA
		FROM INDICADOR_OPERACAO_IBS_CBS ORDER BY IOIC_CD, IOIC_INICIO_VIGENCIA`,
		func(r *sql.Rows) error {
			var i rtc.Indicador
			var f sql.NullString
			if err := r.Scan(&i.Codigo, &i.LocalIncidencia, &i.TipoOperacao, &i.Inicio, &f); err != nil {
				return err
			}
			i.Fim = fim(f)
			i.TipoOperacao = strings.Join(strings.Fields(i.TipoOperacao), " ")
			t.Indicadores = append(t.Indicadores, i)
			return nil
		}); err != nil {
		return nil, err
	}

	// Ligações do Anexo VIII: só as de cClassTrib aplicável à NFS-e; sem as
	// linhas repetidas que a tabela oficial ainda tem.
	if err := q(`SELECT DISTINCT l.CNIL_LSLC_CD, l.CNIL_NBS_CD, i.IOIC_CD, c.CLTR_CD,
			l.CNIL_INICIO_VIGENCIA, l.CNIL_FIM_VIGENCIA, l.CNIL_IN_PS_ONEROSA, l.CNIL_IN_ADQ_EXTERIOR
		FROM CLASSIF_NBS_INDOP_LC l
		JOIN INDICADOR_OPERACAO_IBS_CBS i ON i.IOIC_ID = l.CNIL_IOIC_ID
		JOIN CLASSIFICACAO_TRIBUTARIA c ON c.CLTR_ID = l.CNIL_CLTR_ID
		WHERE EXISTS (SELECT 1 FROM TIPO_DFE_CLASSIFICACAO d WHERE d.TDCL_CLTR_ID = c.CLTR_ID AND d.TDCL_TPDF_ID = `+strconv.Itoa(tipoNFSe)+`)
		ORDER BY 1, 2, 5, 3, 4`,
		func(r *sql.Rows) error {
			var s rtc.Ligacao
			var f sql.NullString
			var onerosa, exterior int
			if err := r.Scan(&s.ItemLC116, &s.NBS, &s.CIndOp, &s.CClassTrib, &s.Inicio, &f, &onerosa, &exterior); err != nil {
				return err
			}
			s.Fim, s.Onerosa, s.AdquirenteExterior = fim(f), onerosa == 1, exterior == 1
			t.Servicos = append(t.Servicos, s)
			return nil
		}); err != nil {
		return nil, err
	}

	if err := q(`SELECT LSLC_CD, LSLC_DESCRICAO FROM LISTA_SERVICOS_LC_116 ORDER BY LSLC_CD`,
		func(r *sql.Rows) error {
			var i rtc.ItemLC116
			if err := r.Scan(&i.Codigo, &i.Descricao); err != nil {
				return err
			}
			t.LC116 = append(t.LC116, i)
			return nil
		}); err != nil {
		return nil, err
	}

	if err := q(`SELECT NBS_CD, NBS_DESCRICAO, NBS_INICIO_VIGENCIA, NBS_FIM_VIGENCIA FROM NBS ORDER BY NBS_CD`,
		func(r *sql.Rows) error {
			var n rtc.NBS
			var f sql.NullString
			if err := r.Scan(&n.Codigo, &n.Descricao, &n.Inicio, &f); err != nil {
				return err
			}
			n.Fim = fim(f)
			t.NBS = append(t.NBS, n)
			return nil
		}); err != nil {
		return nil, err
	}
	return t, nil
}
